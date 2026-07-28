package service

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	portDialTimeout = 2 * time.Second
	scanConcurrency = 20
	maxScanPorts    = 100
	maxHostnameLen  = 253
)

var hostnamePattern = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?(\.[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?)*$`)

var commonPorts = []int{
	21, 22, 23, 25, 53, 80, 110, 143, 194, 443,
	445, 587, 993, 995, 1433, 1723, 3306, 3389, 5432, 5900,
	8080, 25565,
}

type PortCheckRequest struct {
	Host string `json:"host"`
	Port int    `json:"port"`
}

type PortCheckResult struct {
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Status string `json:"status"`
}

type PortScanRequest struct {
	Host  string `json:"host"`
	Ports []int  `json:"ports,omitempty"`
}

type PortScanResult struct {
	Host    string            `json:"host"`
	Results []PortCheckResult `json:"results"`
}

type PortCheckService struct {
	dialTimeout time.Duration
}

func NewPortCheckService() *PortCheckService {
	return &PortCheckService{dialTimeout: portDialTimeout}
}

func (s *PortCheckService) CheckPort(ctx context.Context, request PortCheckRequest) (PortCheckResult, error) {
	host, err := validateHost(request.Host)
	if err != nil {
		return PortCheckResult{}, err
	}
	port, err := validatePort(request.Port)
	if err != nil {
		return PortCheckResult{}, err
	}

	return PortCheckResult{Host: host, Port: port, Status: s.dial(ctx, host, port)}, nil
}

func (s *PortCheckService) ScanPorts(ctx context.Context, request PortScanRequest) (PortScanResult, error) {
	host, err := validateHost(request.Host)
	if err != nil {
		return PortScanResult{}, err
	}

	ports := request.Ports
	if len(ports) == 0 {
		ports = commonPorts
	}
	if len(ports) > maxScanPorts {
		return PortScanResult{}, subnet.CodeError{Code: "TOO_MANY_PORTS", Err: errors.New("too many ports requested")}
	}
	for _, port := range ports {
		if _, err := validatePort(port); err != nil {
			return PortScanResult{}, err
		}
	}

	results := make([]PortCheckResult, len(ports))
	semaphore := make(chan struct{}, scanConcurrency)
	var wg sync.WaitGroup

	for i, port := range ports {
		wg.Add(1)
		semaphore <- struct{}{}
		go func(index, port int) {
			defer wg.Done()
			defer func() { <-semaphore }()
			results[index] = PortCheckResult{Host: host, Port: port, Status: s.dial(ctx, host, port)}
		}(i, port)
	}
	wg.Wait()

	return PortScanResult{Host: host, Results: results}, nil
}

func (s *PortCheckService) dial(ctx context.Context, host string, port int) string {
	return dialPort(ctx, s.dialTimeout, host, port)
}

// dialPort is the shared "is this port open" probe every port-scanning
// feature in this package uses. It takes its timeout as a parameter
// (rather than being a fixed method on one service) so a feature that
// needs a different latency/accuracy trade-off — Bulk Port Audit's
// per-target pacing, for instance — can use a shorter timeout without
// changing what Port Checker/Network Scanner do.
func dialPort(ctx context.Context, timeout time.Duration, host string, port int) string {
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		if isConnectionRefused(err) {
			return "closed"
		}
		return "filtered"
	}
	_ = conn.Close()
	return "open"
}

func validateHost(value string) (string, error) {
	trimmed := strings.TrimSpace(value)

	if addr, err := netip.ParseAddr(trimmed); err == nil && addr.Is4() {
		return addr.String(), nil
	}

	if trimmed != "" && len(trimmed) <= maxHostnameLen && hostnamePattern.MatchString(trimmed) {
		return trimmed, nil
	}

	return "", subnet.CodeError{Code: "INVALID_HOST", Err: errors.New("invalid ipv4 address or hostname")}
}

func validatePort(port int) (int, error) {
	if port < 1 || port > 65535 {
		return 0, subnet.CodeError{Code: "INVALID_PORT", Err: errors.New("invalid port")}
	}
	return port, nil
}
