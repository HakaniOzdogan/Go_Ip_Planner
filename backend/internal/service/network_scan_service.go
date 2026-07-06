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
	Ports          []PortCheckResult `json:"ports,omitempty"`
}

type NetworkScanResult struct {
	Targets      string              `json:"targets"`
	HostsScanned int                 `json:"hostsScanned"`
	AliveCount   int                 `json:"aliveCount"`
	Results      []NetworkHostResult `json:"results"`
}

// ScanEvent is one message in a ScanNetworkStream: either a single host that
// just finished (with a running total attached, so the caller doesn't have
// to keep its own counters) or the terminal "done"/"error" event.
type ScanEvent struct {
	Type    string             `json:"type"` // "host" | "done" | "error"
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

				result := s.scanHost(ctx, host, ports)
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

func (s *NetworkScanService) scanHost(ctx context.Context, host string, ports []int) NetworkHostResult {
	start := time.Now()
	alive := s.probeAlive(ctx, host)
	if !alive {
		return NetworkHostResult{Host: host, Alive: false}
	}

	result := NetworkHostResult{
		Host:           host,
		Alive:          true,
		ResponseTimeMs: time.Since(start).Milliseconds(),
	}

	if names, err := net.DefaultResolver.LookupAddr(ctx, host); err == nil && len(names) > 0 {
		result.Hostname = strings.TrimSuffix(names[0], ".")
	}

	if len(ports) > 0 {
		scan, err := s.portCheck.ScanPorts(ctx, PortScanRequest{Host: host, Ports: ports})
		if err == nil {
			result.Ports = scan.Results
		}
	}

	return result
}

// probeAlive treats both a successful connection and an actively refused one
// as signs of life, since a refusal still means something answered on that IP.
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
	return false
}
