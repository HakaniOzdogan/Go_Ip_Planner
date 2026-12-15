package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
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

	// correlationWindow/correlationDistinctCategories: a source that trips
	// this many DIFFERENT rule categories within this window is raised as
	// its own, higher-confidence "correlated_attack" alert — a port scan
	// alone might be a vulnerability scanner or noisy monitoring tool, but
	// a port scan AND a malicious payload from the same source minutes
	// apart looks like a real, coordinated attempt, not an isolated event.
	correlationWindow             = 5 * time.Minute
	correlationDistinctCategories = 2
)

// maliciousPayloadPatterns is a small, illustrative set of byte patterns
// commonly seen in injection/exploit attempts — not an exhaustive
// signature database (a real IDS would use thousands of rules from a
// maintained feed), just enough to demonstrate payload-level inspection
// alongside the header/behavior-only rules above.
var maliciousPayloadPatterns = []string{
	"' or '1'='1",
	"' or 1=1",
	"union select",
	"; drop table",
	"<script",
	"javascript:",
	"onerror=",
	"../../../",
	"..\\..\\",
	"; cat /etc/passwd",
	"| nc ",
}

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
	Category  string `json:"category"` // "port_scan" | "syn_flood" | "icmp_flood" | "arp_spoof" | "malicious_payload" | "correlated_attack"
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

	// sourceAlertCategories[sourceIP][category] = last-seen time — which
	// distinct alert categories a source has triggered recently, pruned to
	// correlationWindow before each check. This is what checkCorrelation
	// uses to notice a source tripping multiple different rules, not just
	// one repeatedly.
	sourceAlertCategories map[string]map[string]time.Time
}

func newIDSState() *idsState {
	return &idsState{
		portContacts:          make(map[string]map[int]time.Time),
		synTimestamps:         make(map[string][]time.Time),
		icmpTimestamps:        make(map[string][]time.Time),
		arpTable:              make(map[string]string),
		lastAlertAt:           make(map[string]time.Time),
		sourceAlertCategories: make(map[string]map[string]time.Time),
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

	rawRaise := func(alert IDSAlert) {
		alertsRaised++
		alert.ID = newIDSAlertID()
		alert.Timestamp = time.Now().Format(time.RFC3339)
		events <- IDSEvent{Type: "alert", Alert: &alert}
	}

	// Every alert passes through checkCorrelation on its way out — this is
	// the one place that sees ALL categories together, regardless of which
	// rule raised them, so it's where a multi-category pattern from the
	// same source can be noticed.
	raise := func(alert IDSAlert) {
		rawRaise(alert)
		checkCorrelation(state, alert, rawRaise)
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

// analyzePacket runs the packet through whichever of the rules its layers
// are relevant to. The header/behavior rules (port scan, SYN/ICMP flood,
// ARP spoof) are independent — a single packet can legitimately trigger at
// most one of them (a TCP SYN is never also an ARP reply). Payload
// inspection is a separate, additional check on top of that: a TCP packet
// carrying data checks both its own SYN/ACK flags AND its payload content,
// since those are two different things being asked ("is this connection
// pattern suspicious" vs "does this packet's content look malicious").
func analyzePacket(packet gopacket.Packet, state *idsState, raise func(IDSAlert)) {
	if tcpLayer := packet.Layer(layers.LayerTypeTCP); tcpLayer != nil {
		tcp, _ := tcpLayer.(*layers.TCP)
		netLayer := packet.NetworkLayer()
		if netLayer == nil {
			return
		}
		src, _ := netLayer.NetworkFlow().Endpoints()
		srcIP := src.String()

		if tcp.SYN {
			if !tcp.ACK {
				checkPortScan(state, srcIP, int(tcp.DstPort), raise)
			}
			checkSynFlood(state, srcIP, raise)
		}

		if len(tcp.Payload) > 0 {
			checkPayloadSignatures(state, srcIP, tcp.Payload, raise)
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

// checkPortScan, and every check function below it, follows the same
// "lock, mutate, decide, unlock, THEN raise" shape — raise is never called
// while state.mu is held. That matters now that raise (see the wrapper in
// StartMonitoring) also runs checkCorrelation, which takes the same lock:
// calling it while still holding state.mu would deadlock a mutex against
// itself.
func checkPortScan(state *idsState, srcIP string, dstPort int, raise func(IDSAlert)) {
	state.mu.Lock()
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
	portCount := len(ports)
	shouldAlert := portCount >= portScanThreshold && !state.coolingDown("port_scan", srcIP)
	state.mu.Unlock()

	if shouldAlert {
		raise(IDSAlert{
			Severity: "medium",
			Category: "port_scan",
			SourceIP: srcIP,
			Detail:   fmt.Sprintf("%s reached %d distinct ports within %s — looks like a port scan.", srcIP, portCount, portScanWindow),
		})
	}
}

func checkSynFlood(state *idsState, srcIP string, raise func(IDSAlert)) {
	state.mu.Lock()
	now := time.Now()
	timestamps := append(state.synTimestamps[srcIP], now)
	pruned := timestamps[:0]
	for _, t := range timestamps {
		if now.Sub(t) <= synFloodWindow {
			pruned = append(pruned, t)
		}
	}
	state.synTimestamps[srcIP] = pruned
	synCount := len(pruned)
	shouldAlert := synCount >= synFloodThreshold && !state.coolingDown("syn_flood", srcIP)
	state.mu.Unlock()

	if shouldAlert {
		raise(IDSAlert{
			Severity: "high",
			Category: "syn_flood",
			SourceIP: srcIP,
			Detail:   fmt.Sprintf("%s sent %d SYN packets within %s — possible SYN flood.", srcIP, synCount, synFloodWindow),
		})
	}
}

func checkICMPFlood(state *idsState, srcIP string, raise func(IDSAlert)) {
	state.mu.Lock()
	now := time.Now()
	timestamps := append(state.icmpTimestamps[srcIP], now)
	pruned := timestamps[:0]
	for _, t := range timestamps {
		if now.Sub(t) <= icmpFloodWindow {
			pruned = append(pruned, t)
		}
	}
	state.icmpTimestamps[srcIP] = pruned
	icmpCount := len(pruned)
	shouldAlert := icmpCount >= icmpFloodThreshold && !state.coolingDown("icmp_flood", srcIP)
	state.mu.Unlock()

	if shouldAlert {
		raise(IDSAlert{
			Severity: "medium",
			Category: "icmp_flood",
			SourceIP: srcIP,
			Detail:   fmt.Sprintf("%s sent %d ICMP echo requests within %s — possible ping flood.", srcIP, icmpCount, icmpFloodWindow),
		})
	}
}

func checkARPSpoof(state *idsState, ip, mac string, raise func(IDSAlert)) {
	if ip == "" || mac == "" {
		return
	}
	state.mu.Lock()
	previous, seen := state.arpTable[ip]
	state.arpTable[ip] = mac
	// A first sighting has nothing to compare against — only a change is
	// suspicious, since every IP has to be seen for the first time once.
	changed := seen && previous != mac
	shouldAlert := changed && !state.coolingDown("arp_spoof", ip)
	state.mu.Unlock()

	if shouldAlert {
		raise(IDSAlert{
			Severity: "high",
			Category: "arp_spoof",
			SourceIP: ip,
			TargetIP: mac,
			Detail:   fmt.Sprintf("%s was at MAC %s, now claims to be at %s — possible ARP spoofing.", ip, previous, mac),
		})
	}
}

// checkPayloadSignatures is this tool's small step into deep packet
// inspection (DPI): the other four rules only ever look at headers/timing
// (how many, how often) — this is the one place that looks at what a
// packet actually CONTAINS. A single substring match against
// maliciousPayloadPatterns is enough to flag it; scanning stops at the
// first hit rather than trying to find every pattern in the payload.
func checkPayloadSignatures(state *idsState, srcIP string, payload []byte, raise func(IDSAlert)) {
	text := strings.ToLower(string(payload))
	for _, pattern := range maliciousPayloadPatterns {
		if !strings.Contains(text, pattern) {
			continue
		}
		state.mu.Lock()
		cooling := state.coolingDown("malicious_payload", srcIP)
		state.mu.Unlock()
		if !cooling {
			raise(IDSAlert{
				Severity: "high",
				Category: "malicious_payload",
				SourceIP: srcIP,
				Detail:   fmt.Sprintf("%s sent a packet containing a known-suspicious pattern (%q) — possible injection/exploit attempt.", srcIP, pattern),
			})
		}
		return
	}
}

// checkCorrelation is this tool's step into event correlation: it doesn't
// detect anything on its own, it watches what the OTHER rules have already
// found. A source tripping several DIFFERENT categories within
// correlationWindow is a much stronger signal than any one of those alerts
// alone — an isolated port scan might just be a vulnerability scanner or a
// noisy monitoring tool, but a port scan followed by a malicious-payload
// hit from the same source minutes later looks like a real, coordinated
// attempt. This runs on every alert (see the raise wrapper in
// StartMonitoring) but only ever raises its own alert once the distinct-
// category threshold is actually crossed.
func checkCorrelation(state *idsState, alert IDSAlert, raise func(IDSAlert)) {
	if alert.SourceIP == "" || alert.Category == "correlated_attack" {
		return
	}

	state.mu.Lock()
	categories, ok := state.sourceAlertCategories[alert.SourceIP]
	if !ok {
		categories = make(map[string]time.Time)
		state.sourceAlertCategories[alert.SourceIP] = categories
	}
	now := time.Now()
	categories[alert.Category] = now
	for category, seen := range categories {
		if now.Sub(seen) > correlationWindow {
			delete(categories, category)
		}
	}
	var names []string
	shouldAlert := len(categories) >= correlationDistinctCategories && !state.coolingDown("correlated_attack", alert.SourceIP)
	if shouldAlert {
		names = make([]string, 0, len(categories))
		for category := range categories {
			names = append(names, category)
		}
		sort.Strings(names)
	}
	categoryCount := len(categories)
	state.mu.Unlock()

	if shouldAlert {
		raise(IDSAlert{
			Severity: "high",
			Category: "correlated_attack",
			SourceIP: alert.SourceIP,
			Detail:   fmt.Sprintf("%s triggered %d different alert types (%s) within %s — looks like a coordinated attack, not an isolated event.", alert.SourceIP, categoryCount, strings.Join(names, ", "), correlationWindow),
		})
	}
}
