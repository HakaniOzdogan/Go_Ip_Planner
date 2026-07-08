package service

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcap"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	captureSnapLen = 65536
	capturePromisc = true
	captureTimeout = 500 * time.Millisecond
	maxPacketBurst = 4096 // safety cap so a runaway capture can't loop forever server-side

	// activitySnapLen is tiny because the activity stream only ever reads
	// handle.Stats() counters — it never decodes a packet, so there's no
	// reason to let Npcap copy full frames into the capture buffer.
	activitySnapLen     = 64
	activitySampleEvery = 1 * time.Second
)

type NetworkInterfaceInfo struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Addresses   []string `json:"addresses,omitempty"`
	// Cidr is this interface's own IPv4 subnet in CIDR notation (e.g.
	// "192.168.1.104/24"), used to auto-scan "devices on this network"
	// without the caller having to know or type the range themselves.
	// Left empty if the interface's subnet mask couldn't be resolved.
	Cidr string `json:"cidr,omitempty"`
}

type PacketCaptureRequest struct {
	Interface string `json:"interface"`
	// Filter uses the same BPF capture-filter syntax Wireshark itself uses
	// (e.g. "tcp port 443", "host 192.168.1.1") — anyone who already knows
	// Wireshark's filter box can use it here unchanged.
	Filter string `json:"filter,omitempty"`
}

// PacketInfo carries header metadata (addresses, ports, protocol, length), a
// short decoded summary, and the full raw frame as hex (RawHex) for a
// Wireshark-style byte view. This app's own responsible-use note already
// tells the user to only capture on networks/interfaces they own or have
// permission to monitor — the same rule that applies to running Wireshark
// itself applies here.
type PacketInfo struct {
	Number    int    `json:"number"`
	Timestamp string `json:"timestamp"`
	SrcIP     string `json:"srcIp,omitempty"`
	DstIP     string `json:"dstIp,omitempty"`
	SrcPort   int    `json:"srcPort,omitempty"`
	DstPort   int    `json:"dstPort,omitempty"`
	Protocol  string `json:"protocol"`
	Length    int    `json:"length"`
	Info      string `json:"info"`
	// RawHex is the complete captured frame (Ethernet header through
	// payload), hex-encoded, so the frontend can render an offset/hex/ASCII
	// dump the same way Wireshark's bottom pane does.
	RawHex string `json:"rawHex,omitempty"`
	// StreamID groups packets that belong to the same TCP/UDP conversation
	// regardless of direction, so the UI can show "everything that belongs
	// with this packet" the way Wireshark's Follow Stream does — 0 means the
	// packet has no ports (ARP, ICMPv4, ...) and isn't part of a stream.
	StreamID int `json:"streamId,omitempty"`
}

// streamTracker assigns a stable, direction-independent ID to each TCP/UDP
// conversation seen during a single capture session, so packets flowing
// A->B and B->A land in the same stream.
type streamTracker struct {
	ids  map[string]int
	next int
}

func newStreamTracker() *streamTracker {
	return &streamTracker{ids: make(map[string]int)}
}

func (t *streamTracker) assign(protocol, endpointA, endpointB string) int {
	if endpointA == "" || endpointB == "" {
		return 0
	}
	key := protocol + "|" + endpointA + "|" + endpointB
	if endpointB < endpointA {
		key = protocol + "|" + endpointB + "|" + endpointA
	}
	if id, ok := t.ids[key]; ok {
		return id
	}
	t.next++
	t.ids[key] = t.next
	return t.next
}

type CaptureEvent struct {
	Type    string      `json:"type"` // "packet" | "started" | "stopped" | "error"
	Packet  *PacketInfo `json:"packet,omitempty"`
	Code    string      `json:"code,omitempty"`
	Message string      `json:"message,omitempty"`
}

// InterfaceActivity is one interface's traffic sample for the Wireshark-style
// start screen — enough to draw a mini sparkline and a live/idle indicator
// next to each interface row, before the user has picked one to capture on.
type InterfaceActivity struct {
	Interface        string `json:"interface"`
	PacketsPerSecond int    `json:"packetsPerSecond"`
	Live             bool   `json:"live"`
	// Unavailable is true when the interface couldn't be opened at all (e.g.
	// a pseudo-adapter that rejects capture, or one already in use) — the
	// frontend falls back to a plain "no data" label instead of a flat graph.
	Unavailable bool `json:"unavailable"`
}

type ActivityEvent struct {
	Type       string              `json:"type"` // "activity" | "stopped" | "error"
	Activities []InterfaceActivity `json:"activities,omitempty"`
	Code       string              `json:"code,omitempty"`
	Message    string              `json:"message,omitempty"`
}

type PacketCaptureService struct{}

func NewPacketCaptureService() *PacketCaptureService {
	return &PacketCaptureService{}
}

// ListInterfaces surfaces every capture-capable device Npcap knows about —
// the same list Wireshark's "Capture" start screen shows.
func (s *PacketCaptureService) ListInterfaces() ([]NetworkInterfaceInfo, error) {
	devices, err := pcap.FindAllDevs()
	if err != nil {
		return nil, subnet.CodeError{Code: "CAPTURE_UNAVAILABLE", Err: err}
	}

	infos := make([]NetworkInterfaceInfo, 0, len(devices))
	for _, dev := range devices {
		addrs := make([]string, 0, len(dev.Addresses))
		for _, a := range dev.Addresses {
			if a.IP != nil {
				addrs = append(addrs, a.IP.String())
			}
		}

		var cidr string
		// Best-effort: some pseudo-adapters have no stdlib net.Interface
		// counterpart to correlate against, in which case Cidr is just left
		// empty rather than failing the whole interface list.
		if _, ipNet, err := resolveInterfaceDetails(dev.Name); err == nil {
			cidr = ipNet.String()
		}

		infos = append(infos, NetworkInterfaceInfo{
			Name:        dev.Name,
			Description: dev.Description,
			Addresses:   addrs,
			Cidr:        cidr,
		})
	}
	return infos, nil
}

// StreamInterfaceActivity opens every interface Npcap reports (best-effort —
// interfaces that fail to open, e.g. because they need elevation or are
// already in use, are simply marked Unavailable rather than aborting the
// whole stream) and once a second reports each one's packet-count delta.
// This mirrors what Wireshark's own start screen does to animate its
// per-interface sparklines before a real capture has even started.
func (s *PacketCaptureService) StreamInterfaceActivity(ctx context.Context, events chan<- ActivityEvent) error {
	devices, err := pcap.FindAllDevs()
	if err != nil {
		return subnet.CodeError{Code: "CAPTURE_UNAVAILABLE", Err: err}
	}

	type tracked struct {
		name     string
		handle   *pcap.Handle
		lastSeen uint64
	}

	trackedIfaces := make([]*tracked, 0, len(devices))
	for _, dev := range devices {
		t := &tracked{name: dev.Name}
		if handle, err := pcap.OpenLive(dev.Name, activitySnapLen, false, captureTimeout); err == nil {
			t.handle = handle
			defer handle.Close()
		}
		trackedIfaces = append(trackedIfaces, t)
	}

	ticker := time.NewTicker(activitySampleEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			activities := make([]InterfaceActivity, 0, len(trackedIfaces))
			for _, t := range trackedIfaces {
				if t.handle == nil {
					activities = append(activities, InterfaceActivity{Interface: t.name, Unavailable: true})
					continue
				}
				stats, err := t.handle.Stats()
				if err != nil {
					activities = append(activities, InterfaceActivity{Interface: t.name, Unavailable: true})
					continue
				}
				total := uint64(stats.PacketsReceived)
				var delta uint64
				if total > t.lastSeen {
					delta = total - t.lastSeen
				}
				t.lastSeen = total
				activities = append(activities, InterfaceActivity{
					Interface:        t.name,
					PacketsPerSecond: int(delta),
					Live:             delta > 0,
				})
			}
			events <- ActivityEvent{Type: "activity", Activities: activities}
		}
	}
}

// StartCaptureStream opens a live capture on the requested interface and
// pushes one CaptureEvent per packet onto events until ctx is cancelled
// (the client closing its EventSource connection) or maxPacketBurst is hit.
func (s *PacketCaptureService) StartCaptureStream(ctx context.Context, request PacketCaptureRequest, events chan<- CaptureEvent) error {
	if strings.TrimSpace(request.Interface) == "" {
		return subnet.CodeError{Code: "INVALID_INTERFACE", Err: errors.New("interface is required")}
	}

	handle, err := pcap.OpenLive(request.Interface, captureSnapLen, capturePromisc, captureTimeout)
	if err != nil {
		return subnet.CodeError{Code: "CAPTURE_FAILED", Err: err}
	}
	defer handle.Close()

	if filter := strings.TrimSpace(request.Filter); filter != "" {
		if err := handle.SetBPFFilter(filter); err != nil {
			return subnet.CodeError{Code: "INVALID_FILTER", Err: err}
		}
	}

	events <- CaptureEvent{Type: "started"}

	source := gopacket.NewPacketSource(handle, handle.LinkType())
	packetChan := source.Packets()

	number := 0
	streams := newStreamTracker()
	for {
		select {
		case <-ctx.Done():
			events <- CaptureEvent{Type: "stopped"}
			return nil
		case packet, ok := <-packetChan:
			if !ok {
				events <- CaptureEvent{Type: "stopped"}
				return nil
			}
			number++
			events <- CaptureEvent{Type: "packet", Packet: decodePacket(number, packet, streams)}
			if number >= maxPacketBurst {
				events <- CaptureEvent{Type: "stopped", Message: "Packet limit reached for this session."}
				return nil
			}
		}
	}
}

func decodePacket(number int, packet gopacket.Packet, streams *streamTracker) *PacketInfo {
	info := &PacketInfo{
		Number:    number,
		Timestamp: packet.Metadata().Timestamp.Format("15:04:05.000"),
		RawHex:    hex.EncodeToString(packet.Data()),
		Length:    packet.Metadata().Length,
		Protocol:  "Other",
		Info:      "",
	}

	if netLayer := packet.NetworkLayer(); netLayer != nil {
		src, dst := netLayer.NetworkFlow().Endpoints()
		info.SrcIP = src.String()
		info.DstIP = dst.String()
	}

	switch {
	case packet.Layer(layers.LayerTypeTCP) != nil:
		tcp, _ := packet.Layer(layers.LayerTypeTCP).(*layers.TCP)
		info.Protocol = "TCP"
		info.SrcPort = int(tcp.SrcPort)
		info.DstPort = int(tcp.DstPort)
		info.Info = tcpFlagSummary(tcp)
	case packet.Layer(layers.LayerTypeUDP) != nil:
		udp, _ := packet.Layer(layers.LayerTypeUDP).(*layers.UDP)
		info.Protocol = "UDP"
		info.SrcPort = int(udp.SrcPort)
		info.DstPort = int(udp.DstPort)
		info.Info = fmt.Sprintf("Len=%d", len(udp.Payload))
		if dns, ok := packet.Layer(layers.LayerTypeDNS).(*layers.DNS); ok {
			info.Protocol = "DNS"
			info.Info = dnsSummary(dns)
		}
	case packet.Layer(layers.LayerTypeICMPv4) != nil:
		info.Protocol = "ICMPv4"
		info.Info = "Echo/control message"
	case packet.Layer(layers.LayerTypeARP) != nil:
		arp, _ := packet.Layer(layers.LayerTypeARP).(*layers.ARP)
		info.Protocol = "ARP"
		info.Info = arpSummary(arp)
	default:
		if netLayer := packet.NetworkLayer(); netLayer != nil {
			info.Protocol = netLayer.LayerType().String()
		}
	}

	if info.SrcPort != 0 || info.DstPort != 0 {
		endpointA := fmt.Sprintf("%s:%d", info.SrcIP, info.SrcPort)
		endpointB := fmt.Sprintf("%s:%d", info.DstIP, info.DstPort)
		info.StreamID = streams.assign(info.Protocol, endpointA, endpointB)
	}

	return info
}

func tcpFlagSummary(tcp *layers.TCP) string {
	var flags []string
	if tcp.SYN {
		flags = append(flags, "SYN")
	}
	if tcp.ACK {
		flags = append(flags, "ACK")
	}
	if tcp.FIN {
		flags = append(flags, "FIN")
	}
	if tcp.RST {
		flags = append(flags, "RST")
	}
	if tcp.PSH {
		flags = append(flags, "PSH")
	}
	if len(flags) == 0 {
		return fmt.Sprintf("Seq=%d", tcp.Seq)
	}
	return "[" + strings.Join(flags, ", ") + "] Seq=" + strconv.FormatUint(uint64(tcp.Seq), 10)
}

func dnsSummary(dns *layers.DNS) string {
	if len(dns.Questions) == 0 {
		if dns.QR {
			return fmt.Sprintf("Response, %d answers", len(dns.Answers))
		}
		return "Query"
	}
	q := dns.Questions[0]
	if dns.QR {
		return fmt.Sprintf("Response: %s (%d answers)", string(q.Name), len(dns.Answers))
	}
	return fmt.Sprintf("Query: %s", string(q.Name))
}

func arpSummary(arp *layers.ARP) string {
	if arp.Operation == layers.ARPRequest {
		return fmt.Sprintf("Who has %s? Tell %s", formatIP(arp.DstProtAddress), formatIP(arp.SourceProtAddress))
	}
	return fmt.Sprintf("%s is at %s", formatIP(arp.SourceProtAddress), formatMAC(arp.SourceHwAddress))
}

func formatIP(raw []byte) string {
	if len(raw) != 4 {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d.%d", raw[0], raw[1], raw[2], raw[3])
}

func formatMAC(raw []byte) string {
	parts := make([]string, len(raw))
	for i, b := range raw {
		parts[i] = fmt.Sprintf("%02x", b)
	}
	return strings.Join(parts, ":")
}
