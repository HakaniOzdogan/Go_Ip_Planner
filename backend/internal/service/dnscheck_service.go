package service

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"math/rand"
	"net"
	"net/netip"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/gopacket"
	"github.com/google/gopacket/layers"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	dnsQueryTimeout = 5 * time.Second
	maxDnsNameLen   = 253
)

// dnsResolvers is the fixed set of independent public DNS resolvers queried
// for every check. There is no way for a single backend process to actually
// sit inside 30 countries the way dnschecker.org's own server fleet does, so
// instead of faking geography this queries operators whose anycast networks
// are genuinely run out of different regions — the propagation signal
// (do independent resolvers agree yet) is the same thing dnschecker.org is
// ultimately showing, just sourced from providers rather than physical PoPs.
// Lat/Lon are each provider's publicly known primary location, used only to
// place a pin on the map — not a claim about which anycast node answered.
var dnsResolvers = []struct {
	Provider    string
	Location    string
	CountryCode string
	Server      string
	Lat         float64
	Lon         float64
}{
	{"Google Public DNS", "Mountain View, USA", "us", "8.8.8.8", 37.4, -122.1},
	{"Cloudflare", "San Francisco, USA", "us", "1.1.1.1", 37.8, -122.4},
	{"Quad9", "Zurich, Switzerland", "ch", "9.9.9.9", 47.4, 8.5},
	{"OpenDNS (Cisco)", "San Jose, USA", "us", "208.67.222.222", 37.3, -121.9},
	{"Comodo Secure DNS", "Clifton, USA", "us", "8.26.56.26", 40.9, -74.2},
	{"Verisign", "Reston, USA", "us", "64.6.64.6", 38.96, -77.36},
	{"AdGuard DNS", "Limassol, Cyprus", "cy", "94.140.14.14", 34.7, 33.0},
	{"CleanBrowsing", "Los Angeles, USA", "us", "185.228.168.9", 34.05, -118.24},
	{"Yandex DNS", "Moscow, Russia", "ru", "77.88.8.8", 55.75, 37.6},
	{"DNS.WATCH", "Kaiserslautern, Germany", "de", "84.200.69.80", 49.44, 7.77},
	{"Level3 / CenturyLink", "Denver, USA", "us", "4.2.2.1", 39.74, -104.99},
	{"UncensoredDNS", "Copenhagen, Denmark", "dk", "91.239.100.100", 55.68, 12.57},
}

// dnsRecordTypes maps every selectable record type to the raw DNS type
// number it corresponds to (RFC 1035 for the classic types, RFC 2782 for
// SRV, RFC 4034 for DS/DNSKEY, RFC 6844 for CAA).
var dnsRecordTypes = map[string]layers.DNSType{
	"A":      layers.DNSTypeA,
	"AAAA":   layers.DNSTypeAAAA,
	"CNAME":  layers.DNSTypeCNAME,
	"MX":     layers.DNSTypeMX,
	"TXT":    layers.DNSTypeTXT,
	"NS":     layers.DNSTypeNS,
	"PTR":    layers.DNSTypePTR,
	"SRV":    layers.DNSTypeSRV,
	"SOA":    layers.DNSTypeSOA,
	"CAA":    257,
	"DS":     43,
	"DNSKEY": 48,
}

// dnsNamePattern is deliberately more permissive than the hostname
// validation used for TCP dialing elsewhere in this service package: DNS
// names legitimately use a leading underscore for SRV ("_sip._tcp.example.com")
// and DKIM selectors ("default._domainkey.example.com"), which a strict
// hostname regex would reject.
var dnsNamePattern = regexp.MustCompile(`^[a-zA-Z0-9_]([a-zA-Z0-9_-]{0,61}[a-zA-Z0-9_])?(\.[a-zA-Z0-9_]([a-zA-Z0-9_-]{0,61}[a-zA-Z0-9_])?)*$`)

type DnsCheckRequest struct {
	Domain     string `json:"domain"`
	RecordType string `json:"recordType"`
}

type DnsServerResult struct {
	Provider    string   `json:"provider"`
	Location    string   `json:"location"`
	CountryCode string   `json:"countryCode"`
	Server      string   `json:"server"`
	Lat         float64  `json:"lat"`
	Lon         float64  `json:"lon"`
	Status      string   `json:"status"` // "resolved" | "notFound" | "error"
	Records     []string `json:"records,omitempty"`
	Error       string   `json:"error,omitempty"`
	DurationMs  int64    `json:"durationMs"`
}

type DnsCheckResult struct {
	Domain     string            `json:"domain"`
	RecordType string            `json:"recordType"`
	Servers    []DnsServerResult `json:"servers"`
	// Propagated is true when every resolver that found records agrees on
	// the exact same set — a quick top-line answer before reading the grid.
	Propagated bool `json:"propagated"`
	ResolvedAt int  `json:"resolvedCount"`
	TotalCount int  `json:"totalCount"`
}

type DnsCheckService struct{}

func NewDnsCheckService() *DnsCheckService {
	return &DnsCheckService{}
}

func (s *DnsCheckService) CheckPropagation(ctx context.Context, request DnsCheckRequest) (DnsCheckResult, error) {
	recordType := strings.ToUpper(strings.TrimSpace(request.RecordType))
	if recordType == "" {
		recordType = "A"
	}
	qtype, ok := dnsRecordTypes[recordType]
	if !ok {
		return DnsCheckResult{}, subnet.CodeError{Code: "INVALID_RECORD_TYPE", Err: errors.New("unsupported DNS record type")}
	}

	domain, err := validateQueryName(request.Domain, recordType)
	if err != nil {
		return DnsCheckResult{}, err
	}

	results := make([]DnsServerResult, len(dnsResolvers))
	var wg sync.WaitGroup
	for i, resolver := range dnsResolvers {
		wg.Add(1)
		go func(i int, r struct {
			Provider    string
			Location    string
			CountryCode string
			Server      string
			Lat         float64
			Lon         float64
		}) {
			defer wg.Done()
			results[i] = queryResolver(ctx, r.Provider, r.Location, r.CountryCode, r.Server, r.Lat, r.Lon, domain, recordType, qtype)
		}(i, resolver)
	}
	wg.Wait()

	resolved := 0
	seen := map[string]bool{}
	for _, r := range results {
		if r.Status == "resolved" {
			resolved++
			seen[strings.Join(r.Records, ",")] = true
		}
	}

	return DnsCheckResult{
		Domain:     domain,
		RecordType: recordType,
		Servers:    results,
		Propagated: resolved > 0 && len(seen) == 1,
		ResolvedAt: resolved,
		TotalCount: len(results),
	}, nil
}

// validateQueryName applies type-appropriate validation: PTR takes an IP
// address (it is a reverse lookup), everything else takes a DNS name.
func validateQueryName(raw, recordType string) (string, error) {
	trimmed := strings.TrimSuffix(strings.TrimSpace(raw), ".")

	if recordType == "PTR" {
		addr, err := netip.ParseAddr(trimmed)
		if err != nil {
			return "", subnet.CodeError{Code: "INVALID_HOST", Err: errors.New("PTR lookups require a valid IPv4 or IPv6 address")}
		}
		return addr.String(), nil
	}

	if trimmed == "" || len(trimmed) > maxDnsNameLen || !dnsNamePattern.MatchString(trimmed) {
		return "", subnet.CodeError{Code: "INVALID_HOST", Err: errors.New("invalid domain name")}
	}
	return trimmed, nil
}

// queryResolver runs one lookup against one specific DNS server. Go's
// net.Resolver normally talks to whatever resolver the OS is configured
// with; pointing Dial at a fixed server:53 is what lets the same code query
// twelve different, independent resolvers instead of just the local one.
func queryResolver(ctx context.Context, provider, location, countryCode, server string, lat, lon float64, domain, recordType string, qtype layers.DNSType) DnsServerResult {
	start := time.Now()
	result := DnsServerResult{Provider: provider, Location: location, CountryCode: countryCode, Server: server, Lat: lat, Lon: lon}

	queryCtx, cancel := context.WithTimeout(ctx, dnsQueryTimeout)
	defer cancel()

	var records []string
	var err error

	switch recordType {
	case "A", "AAAA", "CNAME", "MX", "TXT", "NS", "SRV", "PTR":
		records, err = queryStdlib(queryCtx, server, domain, recordType)
	default:
		// SOA, CAA, DS, DNSKEY have no net.Resolver equivalent — Go's
		// standard library only exposes the handful of record types above.
		// These are queried by hand-building a raw DNS/UDP message instead.
		records, err = queryRaw(queryCtx, server, domain, qtype)
	}

	result.DurationMs = time.Since(start).Milliseconds()

	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			result.Status = "notFound"
			return result
		}
		result.Status = "error"
		result.Error = err.Error()
		return result
	}

	if len(records) == 0 {
		result.Status = "notFound"
		return result
	}

	sort.Strings(records)
	result.Status = "resolved"
	result.Records = records
	return result
}

func queryStdlib(ctx context.Context, server, domain, recordType string) ([]string, error) {
	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(dialCtx context.Context, network, _ string) (net.Conn, error) {
			dialer := &net.Dialer{}
			return dialer.DialContext(dialCtx, network, net.JoinHostPort(server, "53"))
		},
	}

	switch recordType {
	case "A":
		ips, err := resolver.LookupIP(ctx, "ip4", domain)
		return ipStrings(ips), err
	case "AAAA":
		ips, err := resolver.LookupIP(ctx, "ip6", domain)
		return ipStrings(ips), err
	case "CNAME":
		cname, err := resolver.LookupCNAME(ctx, domain)
		if err != nil || cname == "" {
			return nil, err
		}
		return []string{strings.TrimSuffix(cname, ".")}, nil
	case "MX":
		mxs, err := resolver.LookupMX(ctx, domain)
		var records []string
		for _, mx := range mxs {
			records = append(records, fmt.Sprintf("%s (priority %d)", strings.TrimSuffix(mx.Host, "."), mx.Pref))
		}
		return records, err
	case "TXT":
		return resolver.LookupTXT(ctx, domain)
	case "NS":
		nss, err := resolver.LookupNS(ctx, domain)
		var records []string
		for _, ns := range nss {
			records = append(records, strings.TrimSuffix(ns.Host, "."))
		}
		return records, err
	case "SRV":
		// Passing empty service/proto tells LookupSRV to treat domain as
		// the already fully-qualified record name instead of building
		// "_service._proto.name" itself.
		_, srvs, err := resolver.LookupSRV(ctx, "", "", domain)
		var records []string
		for _, srv := range srvs {
			records = append(records, fmt.Sprintf("%s:%d (priority %d, weight %d)", strings.TrimSuffix(srv.Target, "."), srv.Port, srv.Priority, srv.Weight))
		}
		return records, err
	case "PTR":
		names, err := resolver.LookupAddr(ctx, domain)
		for i, name := range names {
			names[i] = strings.TrimSuffix(name, ".")
		}
		return names, err
	}

	return nil, nil
}

func ipStrings(ips []net.IP) []string {
	records := make([]string, 0, len(ips))
	for _, ip := range ips {
		records = append(records, ip.String())
	}
	return records
}

// queryRaw hand-builds a DNS query message and parses the response itself,
// for record types (SOA, CAA, DS, DNSKEY) that Go's net.Resolver has no
// lookup method for. gopacket's DNS layer — already a dependency of this
// project for packet capture/send — handles the wire-format header, name
// compression, and question/answer parsing; only the handful of record
// types it doesn't decode into a typed field (CAA, DS) are read from the
// answer's raw RDATA bytes by hand below.
func queryRaw(ctx context.Context, server, domain string, qtype layers.DNSType) ([]string, error) {
	dialer := &net.Dialer{}
	conn, err := dialer.DialContext(ctx, "udp", net.JoinHostPort(server, "53"))
	if err != nil {
		return nil, err
	}
	defer conn.Close()

	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}

	query := layers.DNS{
		ID:      uint16(rand.Intn(65536)),
		OpCode:  layers.DNSOpCodeQuery,
		RD:      true,
		QDCount: 1,
		Questions: []layers.DNSQuestion{
			{Name: []byte(domain), Type: qtype, Class: layers.DNSClassIN},
		},
	}

	buf := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(buf, gopacket.SerializeOptions{FixLengths: true}, &query); err != nil {
		return nil, err
	}
	if _, err := conn.Write(buf.Bytes()); err != nil {
		return nil, err
	}

	raw := make([]byte, 4096)
	n, err := conn.Read(raw)
	if err != nil {
		return nil, err
	}

	var response layers.DNS
	if err := response.DecodeFromBytes(raw[:n], gopacket.NilDecodeFeedback); err != nil {
		return nil, err
	}

	var records []string
	for _, answer := range response.Answers {
		if answer.Type != qtype {
			continue
		}
		if record, ok := decodeRawRecord(answer, qtype); ok {
			records = append(records, record)
		}
	}
	return records, nil
}

func decodeRawRecord(rr layers.DNSResourceRecord, qtype layers.DNSType) (string, bool) {
	switch qtype {
	case layers.DNSTypeSOA:
		return fmt.Sprintf(
			"%s (serial %d, refresh %ds, retry %ds, expire %ds, min-ttl %ds)",
			strings.TrimSuffix(string(rr.SOA.MName), "."),
			rr.SOA.Serial, rr.SOA.Refresh, rr.SOA.Retry, rr.SOA.Expire, rr.SOA.Minimum,
		), true
	case 257: // CAA — RFC 6844: 1-byte flag, 1-byte tag length, tag, then value.
		if len(rr.Data) < 2 {
			return "", false
		}
		flag := rr.Data[0]
		tagLen := int(rr.Data[1])
		if 2+tagLen > len(rr.Data) {
			return "", false
		}
		tag := string(rr.Data[2 : 2+tagLen])
		value := string(rr.Data[2+tagLen:])
		return fmt.Sprintf("%d %s %q", flag, tag, value), true
	case 43: // DS — RFC 4034: 2-byte key tag, 1-byte algorithm, 1-byte digest type, digest.
		if len(rr.Data) < 4 {
			return "", false
		}
		keyTag := uint16(rr.Data[0])<<8 | uint16(rr.Data[1])
		algorithm := rr.Data[2]
		digestType := rr.Data[3]
		digest := hex.EncodeToString(rr.Data[4:])
		return fmt.Sprintf("keytag=%d algorithm=%d digesttype=%d digest=%s", keyTag, algorithm, digestType, digest), true
	case 48: // DNSKEY — RFC 4034: 2-byte flags, 1-byte protocol, 1-byte algorithm, public key.
		if len(rr.Data) < 4 {
			return "", false
		}
		flags := uint16(rr.Data[0])<<8 | uint16(rr.Data[1])
		protocol := rr.Data[2]
		algorithm := rr.Data[3]
		pubKey := base64.StdEncoding.EncodeToString(rr.Data[4:])
		return fmt.Sprintf("flags=%d protocol=%d algorithm=%d pubkey=%s", flags, protocol, algorithm, pubKey), true
	}
	return "", false
}
