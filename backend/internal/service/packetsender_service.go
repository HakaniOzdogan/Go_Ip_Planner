package service

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"strings"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"
	"github.com/google/gopacket/pcap"

	"go-ip-calculator/backend/internal/domain/subnet"
)

// sendReplyWindow is how long SendAndListen keeps listening for a reply
// after injecting the packet — long enough for a same-LAN or internet round
// trip, short enough that a silent target doesn't hang the request forever.
const sendReplyWindow = 3 * time.Second

// PacketSendRequest describes a single hand-built TCP/UDP packet to inject.
// The source address is deliberately absent: it's always derived from
// whichever interface is selected, never taken from client input, so this
// can't be used to spoof a source address.
type PacketSendRequest struct {
	Interface string   `json:"interface"`
	Protocol  string   `json:"protocol"` // "tcp" | "udp"
	DstIP     string   `json:"dstIp"`
	DstPort   int      `json:"dstPort"`
	SrcPort   int      `json:"srcPort,omitempty"` // 0 = random ephemeral port
	Flags     []string `json:"flags,omitempty"`   // TCP only: SYN, ACK, FIN, RST, PSH, URG
	Seq       uint32   `json:"seq,omitempty"`     // 0 = random
	Ack       uint32   `json:"ack,omitempty"`
	Payload   string   `json:"payload,omitempty"`
}

// SendEvent is the SSE payload streamed back while a packet is sent and its
// reply (if any) is awaited — same shape as CaptureEvent so the frontend can
// reuse the same PacketInfo rendering it already has for Packet Capture.
type SendEvent struct {
	Type    string      `json:"type"` // "sent" | "reply" | "timeout" | "done" | "error"
	Packet  *PacketInfo `json:"packet,omitempty"`
	Code    string      `json:"code,omitempty"`
	Message string      `json:"message,omitempty"`
}

type PacketSenderService struct{}

func NewPacketSenderService() *PacketSenderService {
	return &PacketSenderService{}
}

// SendAndListen resolves the next-hop MAC (the destination itself if it's on
// the same subnet as the chosen interface, otherwise the default gateway),
// injects one hand-built Ethernet frame, and then listens on the same
// interface for a reply from the destination for sendReplyWindow before
// giving up.
func (s *PacketSenderService) SendAndListen(ctx context.Context, req PacketSendRequest, events chan<- SendEvent) error {
	protocol := strings.ToLower(strings.TrimSpace(req.Protocol))
	if protocol != "tcp" && protocol != "udp" {
		return subnet.CodeError{Code: "INVALID_PROTOCOL", Err: errors.New("protocol must be tcp or udp")}
	}
	if strings.TrimSpace(req.Interface) == "" {
		return subnet.CodeError{Code: "INVALID_INTERFACE", Err: errors.New("interface is required")}
	}
	dstIP := net.ParseIP(req.DstIP).To4()
	if dstIP == nil {
		return subnet.CodeError{Code: "INVALID_DST_IP", Err: errors.New("destination must be a valid IPv4 address")}
	}
	if req.DstPort < 1 || req.DstPort > 65535 {
		return subnet.CodeError{Code: "INVALID_DST_PORT", Err: errors.New("destination port must be between 1 and 65535")}
	}

	srcMAC, srcIPNet, err := resolveInterfaceDetails(req.Interface)
	if err != nil {
		return subnet.CodeError{Code: "INTERFACE_UNAVAILABLE", Err: err}
	}
	srcIP := srcIPNet.IP.To4()
	if srcIP == nil {
		return subnet.CodeError{Code: "INTERFACE_UNAVAILABLE", Err: errors.New("selected interface has no IPv4 address")}
	}

	// A broadcast destination (the subnet's own X.X.X.255 or the universal
	// 255.255.255.255) is addressed at the Ethernet level directly to
	// ff:ff:ff:ff:ff:ff — ARP doesn't apply, there's no single owner to
	// resolve a MAC for. srcIPNet.Contains would happily say the subnet
	// broadcast address is "in range", so this check has to run first.
	isBroadcast := dstIP.Equal(net.IPv4bcast) || dstIP.Equal(subnetBroadcast(srcIPNet))

	var nextHopMAC net.HardwareAddr
	if isBroadcast {
		nextHopMAC = net.HardwareAddr{0xff, 0xff, 0xff, 0xff, 0xff, 0xff}
	} else {
		nextHopIP := req.DstIP
		if !srcIPNet.Contains(dstIP) {
			gateway, err := defaultGatewayFor(srcIP.String())
			if err != nil {
				return subnet.CodeError{Code: "GATEWAY_NOT_FOUND", Err: err}
			}
			nextHopIP = gateway
		}

		nextHopMAC, err = resolveMAC(ctx, nextHopIP)
		if err != nil {
			return subnet.CodeError{Code: "ARP_FAILED", Err: err}
		}
	}

	srcPort := req.SrcPort
	if srcPort == 0 {
		srcPort = 1024 + rand.Intn(64511)
	}

	packetBytes, err := buildPacket(protocol, srcMAC, nextHopMAC, srcIP, dstIP, srcPort, req)
	if err != nil {
		return subnet.CodeError{Code: "PACKET_BUILD_FAILED", Err: err}
	}

	handle, err := pcap.OpenLive(req.Interface, captureSnapLen, capturePromisc, captureTimeout)
	if err != nil {
		return subnet.CodeError{Code: "CAPTURE_FAILED", Err: err}
	}
	defer handle.Close()

	// Only the destination replying from its own IP/port back to ours counts
	// as a reply — without this filter we'd also match our own outgoing
	// packet, which already has a source host/port matching one side of a
	// plain "host X and port Y" filter. A broadcast send can draw replies
	// from any number of different hosts, each answering from its own real
	// IP (never from the broadcast address itself), so that case drops the
	// "src host" constraint and matches on port alone.
	var replyFilter string
	if isBroadcast {
		replyFilter = fmt.Sprintf("dst host %s and dst port %d and src port %d", srcIP.String(), srcPort, req.DstPort)
	} else {
		replyFilter = fmt.Sprintf("src host %s and src port %d and dst host %s and dst port %d",
			req.DstIP, req.DstPort, srcIP.String(), srcPort)
	}
	if err := handle.SetBPFFilter(replyFilter); err != nil {
		return subnet.CodeError{Code: "INVALID_FILTER", Err: err}
	}

	if err := handle.WritePacketData(packetBytes); err != nil {
		return subnet.CodeError{Code: "SEND_FAILED", Err: err}
	}

	streams := newStreamTracker()
	number := 1
	sentPacket := gopacket.NewPacket(packetBytes, layers.LayerTypeEthernet, gopacket.Default)
	events <- SendEvent{Type: "sent", Packet: decodePacket(number, sentPacket, streams)}

	source := gopacket.NewPacketSource(handle, handle.LinkType())
	packetChan := source.Packets()
	deadline := time.NewTimer(sendReplyWindow)
	defer deadline.Stop()

	gotReply := false
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-deadline.C:
			if gotReply {
				events <- SendEvent{Type: "done"}
			} else {
				events <- SendEvent{Type: "timeout", Message: "No reply received within 3 seconds."}
			}
			return nil
		case packet, ok := <-packetChan:
			if !ok {
				events <- SendEvent{Type: "done"}
				return nil
			}
			number++
			gotReply = true
			events <- SendEvent{Type: "reply", Packet: decodePacket(number, packet, streams)}
		}
	}
}

// resolveInterfaceDetails correlates a pcap device (identified by the name
// pcap.FindAllDevs returns, e.g. Windows's \Device\NPF_{GUID}) with its
// stdlib net.Interface counterpart by matching IPv4 addresses — pcap never
// exposes a MAC address or subnet mask itself, but net.Interface has both.
func resolveInterfaceDetails(pcapDeviceName string) (net.HardwareAddr, *net.IPNet, error) {
	devices, err := pcap.FindAllDevs()
	if err != nil {
		return nil, nil, err
	}

	var device *pcap.Interface
	for i := range devices {
		if devices[i].Name == pcapDeviceName {
			device = &devices[i]
			break
		}
	}
	if device == nil {
		return nil, nil, fmt.Errorf("interface not found: %s", pcapDeviceName)
	}

	deviceIPs := make(map[string]bool, len(device.Addresses))
	for _, a := range device.Addresses {
		if a.IP != nil {
			deviceIPs[a.IP.String()] = true
		}
	}

	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, nil, err
	}
	for _, iface := range ifaces {
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			ipNet, ok := addr.(*net.IPNet)
			if !ok || ipNet.IP.To4() == nil {
				continue
			}
			if deviceIPs[ipNet.IP.String()] {
				return iface.HardwareAddr, ipNet, nil
			}
		}
	}

	return nil, nil, fmt.Errorf("could not resolve MAC address/subnet for interface: %s", pcapDeviceName)
}

// resolveMAC looks up ip in the OS's ARP cache; if it isn't there yet (this
// machine has never talked to it), pingHost nudges the OS into resolving it
// itself, then the cache is read again.
func resolveMAC(ctx context.Context, ip string) (net.HardwareAddr, error) {
	if mac, ok := loadARPTable()[ip]; ok {
		return net.ParseMAC(mac)
	}
	pingHost(ctx, ip)
	if mac, ok := loadARPTable()[ip]; ok {
		return net.ParseMAC(mac)
	}
	return nil, fmt.Errorf("could not resolve MAC address for %s", ip)
}

// Fixed header sizes for the packets this service builds: IPv4 without
// options (IHL=5 -> 20 bytes), TCP without options (DataOffset=5 -> 20
// bytes), and UDP's fixed 8-byte header. PacketSendRequest never carries IP
// or TCP options, so these are constants rather than something computed
// from the layers themselves.
const (
	ipv4HeaderLen = 20
	tcpHeaderLen  = 20
	udpHeaderLen  = 8
)

func buildPacket(protocol string, srcMAC, dstMAC net.HardwareAddr, srcIP, dstIP net.IP, srcPort int, req PacketSendRequest) ([]byte, error) {
	eth := &layers.Ethernet{
		SrcMAC:       srcMAC,
		DstMAC:       dstMAC,
		EthernetType: layers.EthernetTypeIPv4,
	}
	ip := &layers.IPv4{
		Version:  4,
		IHL:      5,
		TTL:      64,
		Id:       uint16(rand.Intn(65536)),
		SrcIP:    srcIP,
		DstIP:    dstIP,
		Protocol: layers.IPProtocolUDP,
	}

	// Neither FixLengths nor ComputeChecksums is set: the IPv4/TCP/UDP length
	// fields and the checksums are both computed by hand below instead of by
	// gopacket.
	opts := gopacket.SerializeOptions{}
	payloadBytes := []byte(req.Payload)
	payload := gopacket.Payload(payloadBytes)

	if protocol == "tcp" {
		ip.Protocol = layers.IPProtocolTCP
		ip.Length = uint16(ipv4HeaderLen + tcpHeaderLen + len(payloadBytes))
		seq := req.Seq
		if seq == 0 {
			seq = rand.Uint32()
		}
		tcp := &layers.TCP{
			SrcPort:    layers.TCPPort(srcPort),
			DstPort:    layers.TCPPort(req.DstPort),
			Seq:        seq,
			Ack:        req.Ack,
			DataOffset: 5,
			Window:     65535,
			SYN:        hasFlag(req.Flags, "SYN"),
			ACK:        hasFlag(req.Flags, "ACK"),
			FIN:        hasFlag(req.Flags, "FIN"),
			RST:        hasFlag(req.Flags, "RST"),
			PSH:        hasFlag(req.Flags, "PSH"),
			URG:        hasFlag(req.Flags, "URG"),
		}

		raw, err := serializeLayers(opts, eth, ip, tcp, payload)
		if err != nil {
			return nil, err
		}
		// gopacket's Ethernet layer pads any frame shorter than the 60-byte
		// Ethernet minimum with trailing zeros, unconditionally — unrelated
		// to FixLengths and not part of the TCP segment. Slicing to the
		// segment length we declared in ip.Length keeps that padding out of
		// the checksum input; raw[34:] would silently include it whenever
		// the real segment came in under ~26 bytes.
		segment := raw[34 : 34+tcpHeaderLen+len(payloadBytes)]
		ip.Checksum = internetChecksum(raw[14:34])
		tcp.Checksum = transportChecksum(layers.IPProtocolTCP, srcIP, dstIP, segment)

		return serializeLayers(opts, eth, ip, tcp, payload)
	}

	ip.Length = uint16(ipv4HeaderLen + udpHeaderLen + len(payloadBytes))
	udp := &layers.UDP{
		SrcPort: layers.UDPPort(srcPort),
		DstPort: layers.UDPPort(req.DstPort),
		Length:  uint16(udpHeaderLen + len(payloadBytes)),
	}

	raw, err := serializeLayers(opts, eth, ip, udp, payload)
	if err != nil {
		return nil, err
	}
	// Same Ethernet-minimum-padding caveat as the TCP branch above.
	segment := raw[34 : 34+udpHeaderLen+len(payloadBytes)]
	ip.Checksum = internetChecksum(raw[14:34])
	udp.Checksum = transportChecksum(layers.IPProtocolUDP, srcIP, dstIP, segment)

	return serializeLayers(opts, eth, ip, udp, payload)
}

func serializeLayers(opts gopacket.SerializeOptions, layerList ...gopacket.SerializableLayer) ([]byte, error) {
	buf := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(buf, opts, layerList...); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// internetChecksum implements the Internet checksum from RFC 1071: sum the
// data as big-endian 16-bit words in one's complement arithmetic, fold any
// carry-out back into the low 16 bits, then take the one's complement of the
// result. It's used both for the IPv4 header checksum and, over a
// pseudo-header, for the TCP/UDP checksum below.
func internetChecksum(data []byte) uint16 {
	var sum uint32
	for i := 0; i+1 < len(data); i += 2 {
		sum += uint32(data[i])<<8 | uint32(data[i+1])
	}
	if len(data)%2 == 1 {
		sum += uint32(data[len(data)-1]) << 8
	}
	for sum > 0xffff {
		sum = (sum & 0xffff) + (sum >> 16)
	}
	return ^uint16(sum)
}

// transportChecksum computes the TCP/UDP checksum over the IPv4
// pseudo-header (source IP, destination IP, a zero byte, the protocol
// number, and the segment length) followed by the segment itself, per
// RFC 793 (TCP) / RFC 768 (UDP). segment must already have its checksum
// field zeroed, which holds here because it's freshly serialized and the
// checksum hasn't been assigned yet.
func transportChecksum(protocol layers.IPProtocol, srcIP, dstIP net.IP, segment []byte) uint16 {
	pseudoHeader := make([]byte, 12+len(segment))
	copy(pseudoHeader[0:4], srcIP.To4())
	copy(pseudoHeader[4:8], dstIP.To4())
	pseudoHeader[8] = 0
	pseudoHeader[9] = byte(protocol)
	binary.BigEndian.PutUint16(pseudoHeader[10:12], uint16(len(segment)))
	copy(pseudoHeader[12:], segment)
	return internetChecksum(pseudoHeader)
}

// subnetBroadcast computes the directed broadcast address for ipNet (e.g.
// 192.168.1.0/24 -> 192.168.1.255) by setting every host bit to 1.
func subnetBroadcast(ipNet *net.IPNet) net.IP {
	ip := ipNet.IP.To4()
	mask := ipNet.Mask
	if ip == nil || len(mask) != net.IPv4len {
		return nil
	}
	bcast := make(net.IP, net.IPv4len)
	for i := range ip {
		bcast[i] = ip[i] | ^mask[i]
	}
	return bcast
}

func hasFlag(flags []string, name string) bool {
	for _, f := range flags {
		if strings.EqualFold(f, name) {
			return true
		}
	}
	return false
}
