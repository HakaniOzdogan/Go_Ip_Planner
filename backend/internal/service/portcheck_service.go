package service

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	portDialTimeout = 2 * time.Second
	scanConcurrency = 20
)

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
	Host string `json:"host"`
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

func (s *PortCheckService) ScanCommonPorts(ctx context.Context, request PortScanRequest) (PortScanResult, error) {
	host, err := validateHost(request.Host)
	if err != nil {
		return PortScanResult{}, err
	}

	results := make([]PortCheckResult, len(commonPorts))
	semaphore := make(chan struct{}, scanConcurrency)
	var wg sync.WaitGroup

	for i, port := range commonPorts {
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
	dialer := net.Dialer{Timeout: s.dialTimeout}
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
	addr, err := netip.ParseAddr(strings.TrimSpace(value))
	if err != nil || !addr.Is4() {
		return "", subnet.CodeError{Code: "INVALID_IP", Err: errors.New("invalid ipv4 address")}
	}
	return addr.String(), nil
}

func validatePort(port int) (int, error) {
	if port < 1 || port > 65535 {
		return 0, subnet.CodeError{Code: "INVALID_PORT", Err: errors.New("invalid port")}
	}
	return port, nil
}
