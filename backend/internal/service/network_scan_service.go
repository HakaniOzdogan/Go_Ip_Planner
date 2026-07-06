package service

import (
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	probeDialTimeout       = 300 * time.Millisecond
	networkScanConcurrency = 50
	// arpRecheckDelay is how long a group waits, after its probes finish,
	// before re-reading the ARP table. Our own TCP/ping probes are often
	// what triggers the OS to resolve a host's MAC in the first place, and
	// that resolution can land just after the probe itself already timed
	// out — this gives it a moment to arrive instead of losing the host.
	arpRecheckDelay = 200 * time.Millisecond
)

// liveProbePorts are checked to decide whether a host is reachable at all,
// independent of whichever ports the caller actually wants scanned.
var liveProbePorts = []int{80, 443, 22, 445, 3389}

type NetworkScanRequest struct {
	// Targets is a comma-separated list of CIDR blocks, full ranges
	// ("a.b.c.d-e.f.g.h") or last-octet shorthand ranges ("a.b.c.1-254").
	// See subnet.ExpandTargets for the exact grammar.
	Targets string `json:"targets"`
	Ports   []int  `json:"ports,omitempty"`
}

type NetworkHostResult struct {
	Host           string            `json:"host"`
	Alive          bool              `json:"alive"`
	Hostname       string            `json:"hostname,omitempty"`
	ResponseTimeMs int64             `json:"responseTimeMs,omitempty"`
	// Mac and Vendor are only ever populated for hosts on the same local
	// network segment as this machine — ARP (which is how these are looked
	// up) is a Layer 2 protocol, so a remote/different-subnet host's MAC is
	// never visible here regardless of how the scan is run.
	Mac    string            `json:"mac,omitempty"`
	Vendor string            `json:"vendor,omitempty"`
	// DeviceType is a best-effort guess (vendor/hostname/open-port hints),
	// never a verified fact — see guessDeviceType.
	DeviceType string            `json:"deviceType,omitempty"`
	Ports      []PortCheckResult `json:"ports,omitempty"`
}

type NetworkScanResult struct {
	Targets      string              `json:"targets"`
	HostsScanned int                 `json:"hostsScanned"`
	AliveCount   int                 `json:"aliveCount"`
	Results      []NetworkHostResult `json:"results"`
}

// ScanEvent is one message in a ScanNetworkStream: a single host that just
// finished, a correction for one reported dead that turned out to be alive
// (see arpRecheckDelay), or the terminal "done"/"error" event. Both "host"
// and "update" carry a running total, so the caller doesn't have to keep
// its own counters.
type ScanEvent struct {
	Type    string             `json:"type"` // "host" | "update" | "done" | "error"
	Host    *NetworkHostResult `json:"host,omitempty"`
	Scanned int                `json:"scanned,omitempty"`
	Total   int                `json:"total,omitempty"`
	Alive   int                `json:"alive,omitempty"`
	Result  *NetworkScanResult `json:"result,omitempty"`
	Code    string             `json:"code,omitempty"`
	Message string             `json:"message,omitempty"`
}

type NetworkScanService struct {
	portCheck *PortCheckService
}

func NewNetworkScanService(portCheck *PortCheckService) *NetworkScanService {
	return &NetworkScanService{portCheck: portCheck}
}

func (s *NetworkScanService) ScanNetwork(ctx context.Context, request NetworkScanRequest) (NetworkScanResult, error) {
	return s.scan(ctx, request, nil)
}

// ScanNetworkStream runs the same scan as ScanNetwork, but also pushes a
// ScanEvent onto events after every host finishes (plus a final "done"
// event carrying the same result ScanNetwork would return). Passing a
// buffered channel lets the caller relay progress to a client — e.g. over
// Server-Sent Events — instead of blocking silently until everything is
// scanned.
func (s *NetworkScanService) ScanNetworkStream(ctx context.Context, request NetworkScanRequest, events chan<- ScanEvent) (NetworkScanResult, error) {
	return s.scan(ctx, request, events)
}

func (s *NetworkScanService) scan(ctx context.Context, request NetworkScanRequest, events chan<- ScanEvent) (NetworkScanResult, error) {
	groups, err := subnet.ExpandTargets(request.Targets)
	if err != nil {
		return NetworkScanResult{}, err
	}

	ports := request.Ports
	if len(ports) > 0 {
		if len(ports) > maxScanPorts {
			return NetworkScanResult{}, subnet.CodeError{Code: "TOO_MANY_PORTS", Err: errors.New("too many ports requested")}
		}
		for _, port := range ports {
			if _, err := validatePort(port); err != nil {
				return NetworkScanResult{}, err
			}
		}
	}

	total := 0
	for _, group := range groups {
		total += len(group.Hosts)
	}

	// Loaded once per scan (not per host) since it shells out to the OS —
	// looking it up per host would mean running "arp -a" hundreds of times
	// for a /24.
	arpTable := loadARPTable()

	var results []NetworkHostResult
	var mu sync.Mutex
	scanned := 0
	aliveCount := 0

	// Groups (comma-separated targets) are scanned one at a time, in the
	// order the caller listed them, so a long target list can't flood the
	// network all at once — only hosts within the current group are probed
	// concurrently.
	for _, group := range groups {
		groupResults := make([]NetworkHostResult, len(group.Hosts))
		semaphore := make(chan struct{}, networkScanConcurrency)
		var wg sync.WaitGroup

		for i, host := range group.Hosts {
			wg.Add(1)
			semaphore <- struct{}{}
			go func(index int, host string) {
				defer wg.Done()
				defer func() { <-semaphore }()

				result := s.scanHost(ctx, host, ports, arpTable)
				groupResults[index] = result

				mu.Lock()
				scanned++
				if result.Alive {
					aliveCount++
				}
				snapshotScanned, snapshotAlive := scanned, aliveCount
				mu.Unlock()

				if events != nil {
					events <- ScanEvent{Type: "host", Host: &result, Scanned: snapshotScanned, Total: total, Alive: snapshotAlive}
				}
			}(i, host)
		}
		wg.Wait()

		s.recheckDeadHosts(ctx, groupResults, ports, total, &mu, &scanned, &aliveCount, events)

		results = append(results, groupResults...)
	}

	final := NetworkScanResult{
		Targets:      request.Targets,
		HostsScanned: scanned,
		AliveCount:   aliveCount,
		Results:      results,
	}

	if events != nil {
		events <- ScanEvent{Type: "done", Result: &final}
	}

	return final, nil
}

func (s *NetworkScanService) scanHost(ctx context.Context, host string, ports []int, arpTable map[string]string) NetworkHostResult {
	start := time.Now()

	// A cached ARP entry means the OS already exchanged Layer 2 frames with
	// this host recently, which is as strong a liveness signal as it gets —
	// and far cheaper than a network round trip, so it's checked first.
	mac, hasARPEntry := arpTable[host]
	if hasARPEntry {
		return s.buildAliveResult(ctx, host, ports, mac, start)
	}

	if !s.probeAlive(ctx, host) {
		return NetworkHostResult{Host: host, Alive: false}
	}
	return s.buildAliveResult(ctx, host, ports, "", start)
}

// buildAliveResult fills in everything else once a host is already known to
// be alive — shared by scanHost (first pass) and recheckDeadHosts (the
// delayed ARP-based correction pass), so both paths enrich a result exactly
// the same way.
func (s *NetworkScanService) buildAliveResult(ctx context.Context, host string, ports []int, mac string, start time.Time) NetworkHostResult {
	result := NetworkHostResult{
		Host:           host,
		Alive:          true,
		ResponseTimeMs: time.Since(start).Milliseconds(),
	}

	if names, err := net.DefaultResolver.LookupAddr(ctx, host); err == nil && len(names) > 0 {
		result.Hostname = strings.TrimSuffix(names[0], ".")
	}

	if mac != "" {
		result.Mac = mac
		result.Vendor = vendorForMAC(mac)
	}

	if len(ports) > 0 {
		scan, err := s.portCheck.ScanPorts(ctx, PortScanRequest{Host: host, Ports: ports})
		if err == nil {
			result.Ports = scan.Results
		}
	}

	result.DeviceType = guessDeviceType(result.Hostname, result.Vendor, result.Ports)

	return result
}

// recheckDeadHosts gives ARP one more chance to catch up before a group's
// results are considered final: our own probes against a dead-looking host
// are frequently what triggers its MAC to resolve in the first place, and
// that can land just after probeAlive already gave up. Any host upgraded
// here is corrected in place in groupResults and, for a streaming scan,
// reported again as an "update" event so a client that already rendered it
// as dead can fix the row instead of it staying wrong for the rest of the
// scan.
func (s *NetworkScanService) recheckDeadHosts(
	ctx context.Context,
	groupResults []NetworkHostResult,
	ports []int,
	total int,
	mu *sync.Mutex,
	scanned *int,
	aliveCount *int,
	events chan<- ScanEvent,
) {
	hasDeadHost := false
	for _, r := range groupResults {
		if !r.Alive {
			hasDeadHost = true
			break
		}
	}
	if !hasDeadHost {
		return
	}

	select {
	case <-ctx.Done():
		return
	case <-time.After(arpRecheckDelay):
	}

	freshARP := loadARPTable()
	for i, r := range groupResults {
		if r.Alive {
			continue
		}
		mac, ok := freshARP[r.Host]
		if !ok {
			continue
		}

		upgraded := s.buildAliveResult(ctx, r.Host, ports, mac, time.Now())
		groupResults[i] = upgraded

		mu.Lock()
		*aliveCount++
		snapshotScanned, snapshotAlive := *scanned, *aliveCount
		mu.Unlock()

		if events != nil {
			events <- ScanEvent{Type: "update", Host: &upgraded, Scanned: snapshotScanned, Total: total, Alive: snapshotAlive}
		}
	}
}

// probeAlive treats both a successful connection and an actively refused one
// as signs of life, since a refusal still means something answered on that IP.
// A host that answers none of the probe ports isn't necessarily down — most
// desktop OSes firewall off inbound connections to exactly these ports by
// default — so an ICMP ping is tried as a last resort before giving up.
func (s *NetworkScanService) probeAlive(ctx context.Context, host string) bool {
	dialer := net.Dialer{Timeout: probeDialTimeout}
	for _, port := range liveProbePorts {
		conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err == nil {
			_ = conn.Close()
			return true
		}
		if isConnectionRefused(err) {
			return true
		}
	}
	return pingHost(ctx, host)
}
