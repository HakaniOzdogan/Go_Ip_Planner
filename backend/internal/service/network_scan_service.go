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
	CIDR  string `json:"cidr"`
	Ports []int  `json:"ports,omitempty"`
}

type NetworkHostResult struct {
	Host           string            `json:"host"`
	Alive          bool              `json:"alive"`
	Hostname       string            `json:"hostname,omitempty"`
	ResponseTimeMs int64             `json:"responseTimeMs,omitempty"`
	Ports          []PortCheckResult `json:"ports,omitempty"`
}

type NetworkScanResult struct {
	Network      string              `json:"network"`
	HostsScanned int                 `json:"hostsScanned"`
	AliveCount   int                 `json:"aliveCount"`
	Results      []NetworkHostResult `json:"results"`
}

type NetworkScanService struct {
	portCheck *PortCheckService
}

func NewNetworkScanService(portCheck *PortCheckService) *NetworkScanService {
	return &NetworkScanService{portCheck: portCheck}
}

func (s *NetworkScanService) ScanNetwork(ctx context.Context, request NetworkScanRequest) (NetworkScanResult, error) {
	hosts, err := subnet.HostList(request.CIDR)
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

	results := make([]NetworkHostResult, len(hosts))
	semaphore := make(chan struct{}, networkScanConcurrency)
	var wg sync.WaitGroup

	for i, host := range hosts {
		wg.Add(1)
		semaphore <- struct{}{}
		go func(index int, host string) {
			defer wg.Done()
			defer func() { <-semaphore }()
			results[index] = s.scanHost(ctx, host, ports)
		}(i, host)
	}
	wg.Wait()

	aliveCount := 0
	for _, result := range results {
		if result.Alive {
			aliveCount++
		}
	}

	return NetworkScanResult{
		Network:      request.CIDR,
		HostsScanned: len(hosts),
		AliveCount:   aliveCount,
		Results:      results,
	}, nil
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
