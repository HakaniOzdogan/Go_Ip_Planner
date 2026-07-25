package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	maxAuditTargets       = 500
	defaultAuditBatchSize = 200
	auditDialConcurrency  = 300 // higher than networkScanConcurrency: many distinct remote IPs, not one host
)

// wellKnownAuditPorts is a broader, audit-specific curated list — kept
// separate from portcheck_service.go's commonPorts (22 entries) so this
// feature's needs never change what the Port Checker panel scans by
// default. It covers the service families a customer-device security
// review actually cares about: classic well-known ports, databases, web
// admin panels, remote management, and common message queues.
var wellKnownAuditPorts = buildWellKnownAuditPorts()

func buildWellKnownAuditPorts() []int {
	ports := []int{
		// Classic well-known services
		20, 21, 22, 23, 25, 37, 43, 53, 67, 68, 69, 70, 79, 80, 88, 109, 110,
		111, 113, 119, 123, 135, 137, 138, 139, 143, 161, 162, 177, 179, 194,
		389, 411, 412, 443, 444, 445, 464, 465, 500, 512, 513, 514, 515, 520,
		521, 543, 544, 548, 554, 587, 591, 593, 631, 636, 646, 691, 860, 873,
		902, 989, 990, 993, 995,
		// Remote management / infra
		1025, 1026, 1027, 1028, 1029, 1080, 1194, 1433, 1434, 1521, 1701,
		1723, 1755, 1812, 1813, 1863, 1900, 2000, 2049, 2082, 2083, 2086,
		2087, 2095, 2096, 2181, 2222, 2375, 2376, 3128, 3260, 3268, 3269,
		3283, 3306, 3389, 3690, 3784, 4333, 4444, 4500, 4567, 4664, 4899,
		5000, 5001, 5002, 5060, 5061, 5222, 5269, 5353, 5357, 5432, 5555,
		5601, 5631, 5632, 5666, 5672, 5683, 5900, 5901, 5938, 5984, 5985,
		5986, 6000, 6379, 6443, 6660, 6661, 6662, 6663, 6664, 6665, 6666,
		6667, 6668, 6669, 6881, 7000, 7001, 7070, 7077, 7199, 7443, 7474,
		7547, 8000, 8001, 8006, 8008, 8009, 8020, 8025, 8042, 8069, 8080,
		8081, 8082, 8083, 8086, 8087, 8088, 8090, 8091, 8181, 8222, 8291,
		8333, 8443, 8444, 8500, 8529, 8600, 8686, 8765, 8834, 8880, 8888,
		8889, 9000, 9001, 9042, 9050, 9090, 9091, 9092, 9093, 9100, 9151,
		9160, 9200, 9300, 9418, 9440, 9443, 9500, 9800, 9900, 9990, 9999,
		10000, 10050, 10051, 10250, 10255, 11211, 11214, 11215, 12345,
		15672, 16992, 16993, 17185, 18080, 19999, 20000, 22105, 24800,
		25565, 27015, 27017, 27018, 28015, 32400, 33060, 37777, 44818,
		47808, 49152, 50000, 50070, 54321, 55443,
	}
	return ports
}

type AuditDevice struct {
	DeviceName   string   `json:"device_name"`
	CustomerName string   `json:"customer_name"`
	DealerName   string   `json:"dealer_name"`
	IPAddresses  []string `json:"ip_addresses"`
}

// BulkPortAuditRequest describes one audit run. Origin picks whether the
// scan actually dials out from this process ("local") or from a remote
// server reached over SSH ("ssh") — everything downstream (batching,
// events, report shape) is identical either way; only the SSH* fields
// matter, and only when Origin == "ssh".
type BulkPortAuditRequest struct {
	Devices   []AuditDevice `json:"devices"`
	PortMode  string        `json:"portMode"`            // "common" | "full" | "custom"
	CustomPorts string      `json:"customPorts,omitempty"` // only used when PortMode == "custom", e.g. "22,80,443,1000-2000"
	BatchSize int           `json:"batchSize,omitempty"` // ports per synchronized round

	Origin        string `json:"origin"` // "local" | "ssh"
	SSHHost       string `json:"sshHost,omitempty"`
	SSHPort       int    `json:"sshPort,omitempty"`
	SSHUsername   string `json:"sshUsername,omitempty"`
	SSHAuthMode   string `json:"sshAuthMode,omitempty"` // "password" | "key"
	SSHPassword   string `json:"sshPassword,omitempty"`
	SSHPrivateKey string `json:"sshPrivateKey,omitempty"`
}

// auditTarget is one (IP, owning device) pair — a device with two
// ip_addresses becomes two targets that share the same device/customer/
// dealer labels, since the report is about IPs, not devices.
type auditTarget struct {
	ip           string
	deviceName   string
	customerName string
	dealerName   string
}

type AuditTargetResult struct {
	IP           string `json:"ip"`
	DeviceName   string `json:"deviceName"`
	CustomerName string `json:"customerName"`
	DealerName   string `json:"dealerName"`
	OpenPorts    []int  `json:"openPorts"`
}

type BulkPortAuditResult struct {
	Targets      []AuditTargetResult `json:"targets"`
	PortsScanned int                 `json:"portsScanned"`
}

// BulkAuditEvent is one message of a running audit's stream. Whether the
// scan is running locally or over SSH, the events emitted are identical in
// shape — the frontend never needs to know which origin produced them.
type BulkAuditEvent struct {
	Type       string               `json:"type"` // "started" | "progress" | "port_open" | "done" | "stopped" | "error"
	PortsDone  int                  `json:"portsDone,omitempty"`
	PortsTotal int                  `json:"portsTotal,omitempty"`
	IP         string               `json:"ip,omitempty"`
	Port       int                  `json:"port,omitempty"`
	DeviceName string               `json:"deviceName,omitempty"`
	Result     *BulkPortAuditResult `json:"result,omitempty"`
	Code       string               `json:"code,omitempty"`
	Message    string               `json:"message,omitempty"`
}

// BulkPortAuditService holds pending jobs (created via CreateJob, consumed
// exactly once via RunJob) keyed by a random ID — the same "register, then
// a separate connection streams it" split Mail Sender's session model
// uses, needed here because the request body (a device list) can be too
// large to put in a GET query string the way other SSE panels do.
type BulkPortAuditService struct {
	portCheck *PortCheckService

	mu   sync.Mutex
	jobs map[string]BulkPortAuditRequest
}

func NewBulkPortAuditService(portCheck *PortCheckService) *BulkPortAuditService {
	return &BulkPortAuditService{portCheck: portCheck, jobs: make(map[string]BulkPortAuditRequest)}
}

func newAuditJobID() (string, error) {
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// CreateJob validates the request and stashes it under a fresh ID; it does
// not scan anything yet — RunJob (triggered by the client opening the SSE
// stream) is what actually starts traffic flowing, mirroring every other
// panel's "connecting is what starts it" rule.
func (s *BulkPortAuditService) CreateJob(req BulkPortAuditRequest) (jobID string, targetCount int, portsTotal int, err error) {
	targets, err := flattenAuditTargets(req.Devices)
	if err != nil {
		return "", 0, 0, err
	}
	if len(targets) == 0 {
		return "", 0, 0, subnet.CodeError{Code: "INVALID_HOST", Err: errors.New("at least one IP address is required")}
	}
	if len(targets) > maxAuditTargets {
		return "", 0, 0, subnet.CodeError{Code: "TOO_MANY_TARGETS", Err: errors.New("too many target IP addresses")}
	}

	ports, err := portListFor(req)
	if err != nil {
		return "", 0, 0, err
	}
	portsTotal = len(ports)

	if req.Origin != "local" && req.Origin != "ssh" {
		return "", 0, 0, subnet.CodeError{Code: "INVALID_PORT_MODE", Err: errors.New("origin must be \"local\" or \"ssh\"")}
	}
	if req.Origin == "ssh" {
		if _, err := validateHost(req.SSHHost); err != nil {
			return "", 0, 0, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: errors.New("a valid SSH host is required")}
		}
	}

	id, err := newAuditJobID()
	if err != nil {
		return "", 0, 0, err
	}
	if req.BatchSize <= 0 {
		req.BatchSize = defaultAuditBatchSize
	}

	s.mu.Lock()
	s.jobs[id] = req
	s.mu.Unlock()

	return id, len(targets), portsTotal, nil
}

func flattenAuditTargets(devices []AuditDevice) ([]auditTarget, error) {
	var targets []auditTarget
	for _, device := range devices {
		for _, raw := range device.IPAddresses {
			ip, err := validateHost(raw)
			if err != nil {
				return nil, err
			}
			targets = append(targets, auditTarget{
				ip:           ip,
				deviceName:   device.DeviceName,
				customerName: device.CustomerName,
				dealerName:   device.DealerName,
			})
		}
	}
	return targets, nil
}

func portListFor(req BulkPortAuditRequest) ([]int, error) {
	switch req.PortMode {
	case "full":
		ports := make([]int, 65535)
		for i := range ports {
			ports[i] = i + 1
		}
		return ports, nil
	case "common":
		return wellKnownAuditPorts, nil
	case "custom":
		return parsePortSpec(req.CustomPorts)
	default:
		return nil, subnet.CodeError{Code: "INVALID_PORT_MODE", Err: errors.New("portMode must be \"common\", \"full\", or \"custom\"")}
	}
}

// parsePortSpec expands an nmap-style port spec ("22,80,443,1000-2000")
// into a sorted, deduplicated port list. Each individual number (both bare
// ports and range endpoints) goes through validatePort, so a typo like
// "99999" is rejected the same way it would be anywhere else in this app,
// rather than silently clamped or ignored.
func parsePortSpec(spec string) ([]int, error) {
	seen := make(map[int]bool)
	var ports []int

	for _, token := range strings.Split(spec, ",") {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		if start, end, ok := strings.Cut(token, "-"); ok {
			startPort, err := strconv.Atoi(strings.TrimSpace(start))
			if err != nil {
				return nil, subnet.CodeError{Code: "INVALID_PORT_RANGE", Err: fmt.Errorf("invalid port range %q", token)}
			}
			endPort, err := strconv.Atoi(strings.TrimSpace(end))
			if err != nil {
				return nil, subnet.CodeError{Code: "INVALID_PORT_RANGE", Err: fmt.Errorf("invalid port range %q", token)}
			}
			if _, err := validatePort(startPort); err != nil {
				return nil, err
			}
			if _, err := validatePort(endPort); err != nil {
				return nil, err
			}
			if startPort > endPort {
				return nil, subnet.CodeError{Code: "INVALID_PORT_RANGE", Err: fmt.Errorf("range start is after end in %q", token)}
			}
			for p := startPort; p <= endPort; p++ {
				if !seen[p] {
					seen[p] = true
					ports = append(ports, p)
				}
			}
			continue
		}

		port, err := strconv.Atoi(token)
		if err != nil {
			return nil, subnet.CodeError{Code: "INVALID_PORT_RANGE", Err: fmt.Errorf("invalid port %q", token)}
		}
		if _, err := validatePort(port); err != nil {
			return nil, err
		}
		if !seen[port] {
			seen[port] = true
			ports = append(ports, port)
		}
	}

	if len(ports) == 0 {
		return nil, subnet.CodeError{Code: "INVALID_PORT_RANGE", Err: errors.New("no ports specified")}
	}
	sort.Ints(ports)
	return ports, nil
}

// RunJob takes over a job registered by CreateJob (removing it from the
// pending map — a stream can only be consumed once) and runs it to
// completion, or until ctx is cancelled.
func (s *BulkPortAuditService) RunJob(ctx context.Context, jobID string, events chan<- BulkAuditEvent) error {
	s.mu.Lock()
	req, ok := s.jobs[jobID]
	if ok {
		delete(s.jobs, jobID)
	}
	s.mu.Unlock()
	if !ok {
		return subnet.CodeError{Code: "JOB_NOT_FOUND", Err: errors.New("audit job not found")}
	}

	targets, err := flattenAuditTargets(req.Devices)
	if err != nil {
		return err
	}
	ports, err := portListFor(req)
	if err != nil {
		return err
	}

	events <- BulkAuditEvent{Type: "started", PortsTotal: len(ports)}

	if req.Origin == "ssh" {
		return s.runRemoteSSHAudit(ctx, req, targets, ports, events)
	}
	return s.runLocalAudit(ctx, targets, ports, req.BatchSize, events)
}

// runLocalAudit is the synchronized-round engine: rather than one port at
// a time against all targets (which, at real-world dial timeouts, would
// take upwards of a day for the full 65535-port range), each round covers
// a batch of ports against every target concurrently. This keeps the
// "everyone gets hit with the same port(s) at the same time" property the
// audit is meant to have, while finishing in minutes instead of hours.
func (s *BulkPortAuditService) runLocalAudit(ctx context.Context, targets []auditTarget, ports []int, batchSize int, events chan<- BulkAuditEvent) error {
	openPorts := make(map[string][]int) // ip -> open ports found so far
	var mu sync.Mutex
	portsDone := 0

	for start := 0; start < len(ports); start += batchSize {
		select {
		case <-ctx.Done():
			events <- BulkAuditEvent{Type: "stopped"}
			return nil
		default:
		}

		end := start + batchSize
		if end > len(ports) {
			end = len(ports)
		}
		batch := ports[start:end]

		var wg sync.WaitGroup
		semaphore := make(chan struct{}, auditDialConcurrency)
		for _, port := range batch {
			for _, target := range targets {
				wg.Add(1)
				semaphore <- struct{}{}
				go func(port int, target auditTarget) {
					defer wg.Done()
					defer func() { <-semaphore }()
					if s.portCheck.dial(ctx, target.ip, port) == "open" {
						mu.Lock()
						openPorts[target.ip] = append(openPorts[target.ip], port)
						mu.Unlock()
						events <- BulkAuditEvent{Type: "port_open", IP: target.ip, Port: port, DeviceName: target.deviceName}
					}
				}(port, target)
			}
		}
		wg.Wait()

		portsDone += len(batch)
		events <- BulkAuditEvent{Type: "progress", PortsDone: portsDone, PortsTotal: len(ports)}
	}

	events <- BulkAuditEvent{Type: "done", Result: buildAuditResult(targets, openPorts, len(ports))}
	return nil
}

func buildAuditResult(targets []auditTarget, openPorts map[string][]int, portsScanned int) *BulkPortAuditResult {
	result := &BulkPortAuditResult{PortsScanned: portsScanned}
	for _, target := range targets {
		// OpenPorts defaults to an empty (non-nil) slice so a target with
		// no open ports marshals as "openPorts":[] rather than
		// "openPorts":null — the frontend calls .length/.join on this
		// unconditionally, the same null-vs-empty-slice pitfall the mail
		// sender's Steps field hit earlier.
		ports := openPorts[target.ip]
		if ports == nil {
			ports = []int{}
		}
		result.Targets = append(result.Targets, AuditTargetResult{
			IP:           target.ip,
			DeviceName:   target.deviceName,
			CustomerName: target.customerName,
			DealerName:   target.dealerName,
			OpenPorts:    ports,
		})
	}
	return result
}
