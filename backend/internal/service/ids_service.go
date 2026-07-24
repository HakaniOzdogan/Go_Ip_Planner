package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcap"

	"go-ip-calculator/backend/internal/domain/subnet"
)

// Detection windows/thresholds. These are hand-picked, explainable numbers
// (not learned from data) — this is a small set of behavior-based heuristics,
// not a signature engine like Snort/Suricata. Real deployments would tune
// these per network; here they're fixed constants so the tool stays simple
// and its behavior stays predictable to read in one file.
const (
	portScanWindow     = 10 * time.Second
	portScanThreshold  = 15 // distinct destination ports from one source within the window
	synFloodWindow     = 5 * time.Second
	synFloodThreshold  = 50 // SYNs from one source within the window
	icmpFloodWindow    = 5 * time.Second
	icmpFloodThreshold = 30 // ICMP echo requests from one source within the window
	idsAlertCooldown   = 30 * time.Second
	idsStatsInterval   = 2 * time.Second
)

type IDSMonitorRequest struct {
	Interface string `json:"interface"`
}

// IDSAlert is one raised detection. Severity and Detail are meant to be
// read directly by a human, not machine-parsed — this tool explains itself
// rather than assigning a CVE-style code.
type IDSAlert struct {
	ID        string `json:"id"`
	Timestamp string `json:"timestamp"`
	Severity  string `json:"severity"` // "low" | "medium" | "high"
	Category  string `json:"category"` // "port_scan" | "syn_flood" | "icmp_flood" | "arp_spoof"
	SourceIP  string `json:"sourceIp,omitempty"`
	TargetIP  string `json:"targetIp,omitempty"`
	Detail    string `json:"detail"`
}

type IDSStats struct {
	PacketsAnalyzed int `json:"packetsAnalyzed"`
	AlertsRaised    int `json:"alertsRaised"`
}

type IDSEvent struct {
	Type    string    `json:"type"` // "started" | "alert" | "stats" | "stopped" | "error"
	Alert   *IDSAlert `json:"alert,omitempty"`
	Stats   *IDSStats `json:"stats,omitempty"`
	Code    string    `json:"code,omitempty"`
	Message string    `json:"message,omitempty"`
}

// idsState holds every sliding-window counter the detection rules need,
// all guarded by one mutex since packets are processed sequentially off a
// single capture loop but read/pruned together.
type idsState struct {
	mu sync.Mutex

	// portContacts[sourceIP][destPort] = last-seen time — a source's set of
	// recently-contacted ports. A large set within portScanWindow is what
	// "port scan" means here: the same pattern a real port scanner produces
	// (many one-off SYNs to different ports in a short burst).
	portContacts map[string]map[int]time.Time

	// synTimestamps/icmpTimestamps[sourceIP] = recent timestamps, pruned to
	// their respective windows before each threshold check.
	synTimestamps  map[string][]time.Time
	icmpTimestamps map[string][]time.Time

	// arpTable[ip] = last MAC address seen claiming that IP. A change is
	// exactly what ARP spoofing looks like on the wire — something new is
	// telling the network "I am this IP now".
	arpTable map[string]string

	// lastAlertAt["category|sourceIP"] = when that alert last fired, so an
	// ongoing scan doesn't produce dozens of near-identical alerts per
	// second.
	lastAlertAt map[string]time.Time
}

func newIDSState() *idsState {
	return &idsState{
		portContacts:   make(map[string]map[int]time.Time),
		synTimestamps:  make(map[string][]time.Time),
		icmpTimestamps: make(map[string][]time.Time),
		arpTable:       make(map[string]string),
		lastAlertAt:    make(map[string]time.Time),
	}
}

// coolingDown reports whether an alert for this category+source fired too
// recently to fire again, and if not, records that it's firing now.
func (s *idsState) coolingDown(category, sourceIP string) bool {
	key := category + "|" + sourceIP
	if last, ok := s.lastAlertAt[key]; ok && time.Since(last) < idsAlertCooldown {
		return true
	}
	s.lastAlertAt[key] = time.Now()
	return false
}

func newIDSAlertID() string {
	buf := make([]byte, 6)
	if _, err := rand.Read(buf); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(buf)
}

type IDSService struct{}

func NewIDSService() *IDSService {
	return &IDSService{}
}

// StartMonitoring opens its own pcap handle on the requested interface —
// separate from (and concurrent with) whatever Packet Capture might have
// open on the same interface, since Npcap allows multiple simultaneous
// listeners — and runs every captured packet through the four detection
// rules below until ctx is cancelled, the same GET+SSE lifecycle
// StartCaptureStream uses (see packetcapture_service.go): connecting opens
// the monitor, the client disconnecting closes it.
func (s *IDSService) StartMonitoring(ctx context.Context, req IDSMonitorRequest, events chan<- IDSEvent) error {
	if req.Interface == "" {
		return subnet.CodeError{Code: "INVALID_INTERFACE", Err: fmt.Errorf("interface is required")}
	}

	handle, err := pcap.OpenLive(req.Interface, captureSnapLen, capturePromisc, captureTimeout)
	if err != nil {
		return subnet.CodeError{Code: "CAPTURE_FAILED", Err: err}
	}
	defer handle.Close()

	events <- IDSEvent{Type: "started"}

	state := newIDSState()
	packetsAnalyzed := 0
	alertsRaised := 0

	raise := func(alert IDSAlert) {
		alertsRaised++
		alert.ID = newIDSAlertID()
		alert.Timestamp = time.Now().Format(time.RFC3339)
		events <- IDSEvent{Type: "alert", Alert: &alert}
	}

	statsTicker := time.NewTicker(idsStatsInterval)
	defer statsTicker.Stop()

	source := gopacket.NewPacketSource(handle, handle.LinkType())
	packetChan := source.Packets()

	for {
		select {
		case <-ctx.Done():
			events <- IDSEvent{Type: "stopped"}
			return nil

		case <-statsTicker.C:
			events <- IDSEvent{Type: "stats", Stats: &IDSStats{PacketsAnalyzed: packetsAnalyzed, AlertsRaised: alertsRaised}}

		case packet, ok := <-packetChan:
			if !ok {
				events <- IDSEvent{Type: "stopped"}
				return nil
			}
			packetsAnalyzed++
			analyzePacket(packet, state, raise)
		}
	}
}

// analyzePacket runs the packet through whichever of the four rules its
// layers are relevant to. Each rule is independent — a single packet can
// legitimately trigger at most one of them (a TCP SYN is never also an
// ARP reply), so there's no ordering dependency between the checks.
func analyzePacket(packet gopacket.Packet, state *idsState, raise func(IDSAlert)) {
	if tcpLayer := packet.Layer(layers.LayerTypeTCP); tcpLayer != nil {
		tcp, _ := tcpLayer.(*layers.TCP)
		if tcp.SYN {
			netLayer := packet.NetworkLayer()
			if netLayer == nil {
				return
			}
			src, _ := netLayer.NetworkFlow().Endpoints()
			srcIP := src.String()

			if !tcp.ACK {
				checkPortScan(state, srcIP, int(tcp.DstPort), raise)
			}
			checkSynFlood(state, srcIP, raise)
		}
		return
	}

	if icmpLayer := packet.Layer(layers.LayerTypeICMPv4); icmpLayer != nil {
		icmp, _ := icmpLayer.(*layers.ICMPv4)
		// TypeEchoRequest is the "ping" itself — a flood of these from one
		// source, rather than replies, is what a ping-flood attacker sends.
		if icmp.TypeCode.Type() == layers.ICMPv4TypeEchoRequest {
			netLayer := packet.NetworkLayer()
			if netLayer == nil {
				return
			}
			src, _ := netLayer.NetworkFlow().Endpoints()
			checkICMPFlood(state, src.String(), raise)
		}
		return
	}

	if arpLayer := packet.Layer(layers.LayerTypeARP); arpLayer != nil {
		arp, _ := arpLayer.(*layers.ARP)
		if arp.Operation == layers.ARPReply {
			checkARPSpoof(state, formatIP(arp.SourceProtAddress), formatMAC(arp.SourceHwAddress), raise)
		}
	}
}

func checkPortScan(state *idsState, srcIP string, dstPort int, raise func(IDSAlert)) {
	state.mu.Lock()
	defer state.mu.Unlock()

	ports, ok := state.portContacts[srcIP]
	if !ok {
		ports = make(map[int]time.Time)
		state.portContacts[srcIP] = ports
	}
	now := time.Now()
	ports[dstPort] = now
	for port, seen := range ports {
		if now.Sub(seen) > portScanWindow {
			delete(ports, port)
		}
	}

	if len(ports) >= portScanThreshold && !state.coolingDown("port_scan", srcIP) {
		raise(IDSAlert{
			Severity: "medium",
			Category: "port_scan",
			SourceIP: srcIP,
			Detail:   fmt.Sprintf("%s reached %d distinct ports within %s — looks like a port scan.", srcIP, len(ports), portScanWindow),
		})
	}
}

func checkSynFlood(state *idsState, srcIP string, raise func(IDSAlert)) {
	state.mu.Lock()
	defer state.mu.Unlock()

	now := time.Now()
	timestamps := append(state.synTimestamps[srcIP], now)
	pruned := timestamps[:0]
	for _, t := range timestamps {
		if now.Sub(t) <= synFloodWindow {
			pruned = append(pruned, t)
		}
	}
	state.synTimestamps[srcIP] = pruned

	if len(pruned) >= synFloodThreshold && !state.coolingDown("syn_flood", srcIP) {
		raise(IDSAlert{
			Severity: "high",
			Category: "syn_flood",
			SourceIP: srcIP,
			Detail:   fmt.Sprintf("%s sent %d SYN packets within %s — possible SYN flood.", srcIP, len(pruned), synFloodWindow),
		})
	}
}

func checkICMPFlood(state *idsState, srcIP string, raise func(IDSAlert)) {
	state.mu.Lock()
	defer state.mu.Unlock()

	now := time.Now()
	timestamps := append(state.icmpTimestamps[srcIP], now)
	pruned := timestamps[:0]
	for _, t := range timestamps {
		if now.Sub(t) <= icmpFloodWindow {
			pruned = append(pruned, t)
		}
	}
	state.icmpTimestamps[srcIP] = pruned

	if len(pruned) >= icmpFloodThreshold && !state.coolingDown("icmp_flood", srcIP) {
		raise(IDSAlert{
			Severity: "medium",
			Category: "icmp_flood",
			SourceIP: srcIP,
			Detail:   fmt.Sprintf("%s sent %d ICMP echo requests within %s — possible ping flood.", srcIP, len(pruned), icmpFloodWindow),
		})
	}
}

func checkARPSpoof(state *idsState, ip, mac string, raise func(IDSAlert)) {
	if ip == "" || mac == "" {
		return
	}
	state.mu.Lock()
	defer state.mu.Unlock()

	previous, seen := state.arpTable[ip]
	state.arpTable[ip] = mac
	// A first sighting has nothing to compare against — only a change is
	// suspicious, since every IP has to be seen for the first time once.
	if !seen || previous == mac {
		return
	}
	if !state.coolingDown("arp_spoof", ip) {
		raise(IDSAlert{
			Severity: "high",
			Category: "arp_spoof",
			SourceIP: ip,
			TargetIP: mac,
			Detail:   fmt.Sprintf("%s was at MAC %s, now claims to be at %s — possible ARP spoofing.", ip, previous, mac),
		})
	}
}
