package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const dnsQueryTimeout = 5 * time.Second

// dnsResolvers is the fixed set of independent public DNS resolvers queried
// for every check. There is no way for a single backend process to actually
// sit inside 30 countries the way dnschecker.org's own server fleet does, so
// instead of faking geography this queries operators whose anycast networks
// are genuinely run out of different regions — the propagation signal
// (do independent resolvers agree yet) is the same thing dnschecker.org is
// ultimately showing, just sourced from providers rather than physical PoPs.
var dnsResolvers = []struct {
	Provider    string
	Location    string
	CountryCode string
	Server      string
}{
	{"Google Public DNS", "Mountain View, USA", "us", "8.8.8.8"},
	{"Cloudflare", "San Francisco, USA", "us", "1.1.1.1"},
	{"Quad9", "Zurich, Switzerland", "ch", "9.9.9.9"},
	{"OpenDNS (Cisco)", "San Jose, USA", "us", "208.67.222.222"},
	{"Comodo Secure DNS", "Clifton, USA", "us", "8.26.56.26"},
	{"Verisign", "Reston, USA", "us", "64.6.64.6"},
	{"AdGuard DNS", "Limassol, Cyprus", "cy", "94.140.14.14"},
	{"CleanBrowsing", "Los Angeles, USA", "us", "185.228.168.9"},
	{"Yandex DNS", "Moscow, Russia", "ru", "77.88.8.8"},
	{"DNS.WATCH", "Kaiserslautern, Germany", "de", "84.200.69.80"},
	{"Level3 / CenturyLink", "Denver, USA", "us", "4.2.2.1"},
	{"UncensoredDNS", "Copenhagen, Denmark", "dk", "91.239.100.100"},
}

var dnsRecordTypes = map[string]bool{
	"A": true, "AAAA": true, "CNAME": true, "MX": true, "TXT": true, "NS": true,
}

type DnsCheckRequest struct {
	Domain     string `json:"domain"`
	RecordType string `json:"recordType"`
}

type DnsServerResult struct {
	Provider    string   `json:"provider"`
	Location    string   `json:"location"`
	CountryCode string   `json:"countryCode"`
	Server      string   `json:"server"`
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
	domain, err := validateHost(strings.TrimSuffix(strings.TrimSpace(request.Domain), "."))
	if err != nil {
		return DnsCheckResult{}, err
	}

	recordType := strings.ToUpper(strings.TrimSpace(request.RecordType))
	if recordType == "" {
		recordType = "A"
	}
	if !dnsRecordTypes[recordType] {
		return DnsCheckResult{}, subnet.CodeError{Code: "INVALID_RECORD_TYPE", Err: errors.New("record type must be one of A, AAAA, CNAME, MX, TXT, NS")}
	}

	results := make([]DnsServerResult, len(dnsResolvers))
	var wg sync.WaitGroup
	for i, resolver := range dnsResolvers {
		wg.Add(1)
		go func(i int, provider, location, countryCode, server string) {
			defer wg.Done()
			results[i] = queryResolver(ctx, provider, location, countryCode, server, domain, recordType)
		}(i, resolver.Provider, resolver.Location, resolver.CountryCode, resolver.Server)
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

// queryResolver runs one lookup against one specific DNS server. Go's
// net.Resolver normally talks to whatever resolver the OS is configured
// with; pointing Dial at a fixed server:53 is what lets the same code query
// twelve different, independent resolvers instead of just the local one.
func queryResolver(ctx context.Context, provider, location, countryCode, server, domain, recordType string) DnsServerResult {
	start := time.Now()
	result := DnsServerResult{Provider: provider, Location: location, CountryCode: countryCode, Server: server}

	queryCtx, cancel := context.WithTimeout(ctx, dnsQueryTimeout)
	defer cancel()

	resolver := &net.Resolver{
		PreferGo: true,
		Dial: func(dialCtx context.Context, network, _ string) (net.Conn, error) {
			dialer := &net.Dialer{}
			return dialer.DialContext(dialCtx, network, net.JoinHostPort(server, "53"))
		},
	}

	var records []string
	var err error

	switch recordType {
	case "A":
		var ips []net.IP
		ips, err = resolver.LookupIP(queryCtx, "ip4", domain)
		for _, ip := range ips {
			records = append(records, ip.String())
		}
	case "AAAA":
		var ips []net.IP
		ips, err = resolver.LookupIP(queryCtx, "ip6", domain)
		for _, ip := range ips {
			records = append(records, ip.String())
		}
	case "CNAME":
		var cname string
		cname, err = resolver.LookupCNAME(queryCtx, domain)
		if err == nil && cname != "" {
			records = []string{strings.TrimSuffix(cname, ".")}
		}
	case "MX":
		var mxs []*net.MX
		mxs, err = resolver.LookupMX(queryCtx, domain)
		for _, mx := range mxs {
			records = append(records, fmt.Sprintf("%s (priority %d)", strings.TrimSuffix(mx.Host, "."), mx.Pref))
		}
	case "TXT":
		records, err = resolver.LookupTXT(queryCtx, domain)
	case "NS":
		var nss []*net.NS
		nss, err = resolver.LookupNS(queryCtx, domain)
		for _, ns := range nss {
			records = append(records, strings.TrimSuffix(ns.Host, "."))
		}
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
