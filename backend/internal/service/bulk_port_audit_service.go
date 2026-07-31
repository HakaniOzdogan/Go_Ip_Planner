package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	maxAuditTargets = 500

	// defaultTargetPortsPerSecond is deliberately conservative: it's the
	// rate this app's own IDS Monitor would need many multiples of before
	// its port-scan rule (15 distinct ports in 10s from one source) fires
	// against any single target. Spreading load across every target IP
	// concurrently (instead of hammering one target fast) is what keeps
	// overall throughput reasonable despite each target seeing a slow,
	// unremarkable trickle of connections.
	//
	// There's deliberately no upper clamp on the rate itself — an
	// arbitrary "detection risk" ceiling here had no actual measurement
	// behind it (unlike this default, which is at least tied to the IDS
	// Monitor's own threshold). The real resource-protection limit is
	// MaxConcurrentDials/maxMaxConcurrentDials below, which bounds actual
	// concurrent connections regardless of how high a rate is configured
	// to produce them.
	defaultTargetPortsPerSecond = 5.0

	// defaultDialTimeoutDomesticMs/defaultDialTimeoutInternationalMs are
	// shorter than Port Checker's own portDialTimeout (2s) — Bulk Port
	// Audit checks far more ports per run, so trimming how long a single
	// non-responding (filtered) port is waited on matters more here. This
	// only affects Bulk Port Audit; Port Checker and Network Scanner keep
	// their own timeout untouched. Domestic (Turkey) targets get a much
	// shorter default because their RTT is low enough that a long timeout
	// only inflates the per-target burst size for no benefit; international
	// targets keep the longer, safer default since their RTT alone can
	// exceed a short timeout and misreport a genuinely open port as closed.
	// Which profile applies to a target is auto-detected from its IP (see
	// turkey_ip_ranges.go); both are user-configurable per job with these
	// as the fallback when left unset.
	defaultDialTimeoutDomesticMs      = 300
	defaultDialTimeoutInternationalMs = 800
	minAuditDialTimeoutMs             = 100
	maxAuditDialTimeoutMs             = 5000

	// minMaxConcurrentDials bounds an explicitly-set MaxConcurrentDials
	// from below. There's no fixed *default* — left unset, the job-wide
	// cap is computed from the actual target count and the per-target
	// burst size (see runLocalAudit), because a fixed number here would
	// either be needlessly restrictive for small jobs or silently
	// throttle a large job back down no matter how high its configured
	// rate is raised.
	minMaxConcurrentDials = 10

	// maxMaxConcurrentDials, unlike the rate ceiling above, IS a real,
	// necessary limit — not a "detection risk" guess. Every concurrent
	// dial holds a real OS socket/ephemeral port for the duration of its
	// timeout; Windows' default dynamic port range is ~16,000 ports
	// total, shared with every other process and with sockets still
	// lingering in TIME_WAIT after they close. Letting the auto-computed
	// concurrency grow unbounded (high rate × many targets × a long
	// timeout all multiply together) can exhaust that pool and crash the
	// whole process — this happened in testing. This clamp applies to
	// BOTH the auto-computed value and an explicitly-set one; there is no
	// "unlimited" option for this setting.
	maxMaxConcurrentDials = 2000

	// defaultPortRetries is how many extra attempts an ambiguous
	// ("filtered", i.e. no response either way) port result gets before
	// being accepted as final. A definitive "open" or "closed" (connection
	// refused) result is never retried.
	defaultPortRetries = 0
	maxPortRetries     = 5

	auditProgressInterval = 1 * time.Second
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
	Devices     []AuditDevice `json:"devices"`
	PortMode    string        `json:"portMode"`              // "common" | "full" | "custom"
	CustomPorts string        `json:"customPorts,omitempty"` // only used when PortMode == "custom", e.g. "22,80,443,1000-2000"

	// TargetRateLimit is how many ports per second each individual target
	// IP is probed at — the knob that trades speed for staying under a
	// target's own port-scan detection threshold. Every target is paced
	// independently and run concurrently, so overall throughput scales
	// with target count even though any single target only ever sees a
	// slow trickle.
	TargetRateLimit float64 `json:"targetRateLimit,omitempty"`

	// DialTimeoutDomesticMs/DialTimeoutInternationalMs are how long (in
	// milliseconds) a filtered/silent port is waited on before being
	// counted as not-open — separately for targets auto-detected as
	// domestic (Turkey) vs international (see turkey_ip_ranges.go).
	// Shorter values trade accuracy for speed — a genuinely open but
	// slow-to-respond port can get misreported as closed. Left unset (or
	// 0), the corresponding default applies; these are the "Gelişmiş
	// Ayarlar" (Advanced Settings) knobs in the panel, following the same
	// default-if-unset rule as TargetRateLimit.
	DialTimeoutDomesticMs      int `json:"dialTimeoutDomesticMs,omitempty"`
	DialTimeoutInternationalMs int `json:"dialTimeoutInternationalMs,omitempty"`

	// MaxConcurrentDials is the total number of connection attempts
	// allowed to be outstanding across the ENTIRE job at once — every
	// target combined, not per target. Left unset (or 0), it's computed
	// automatically from the target count and the per-target burst size
	// implied by the configured rate/timeout — i.e. no extra throttling
	// beyond what's already needed. Set an explicit value only to impose
	// a harder ceiling than that, e.g. to protect the scanning machine's
	// own resources.
	MaxConcurrentDials int `json:"maxConcurrentDials,omitempty"`

	// PortRetries is how many additional attempts a port gets if the
	// first dial comes back ambiguous (filtered/no response). Left unset,
	// no retries (0).
	PortRetries int `json:"portRetries,omitempty"`

	Origin        string `json:"origin"` // "local" | "ssh" | "hybrid" | "dual"
	SSHHost       string `json:"sshHost,omitempty"`
	SSHPort       int    `json:"sshPort,omitempty"`
	SSHUsername   string `json:"sshUsername,omitempty"`
	SSHAuthMode   string `json:"sshAuthMode,omitempty"` // "password" | "key"
	SSHPassword   string `json:"sshPassword,omitempty"`
	SSHPrivateKey string `json:"sshPrivateKey,omitempty"`

	// SSHProfileID, if set, picks a saved connection (see SSHProfileService)
	// instead of the raw SSH* fields above — CreateJob/TestSSHConnection
	// resolve it (including decrypting its stored secret) and fill those
	// fields in server-side, so a saved profile's password/private key
	// never has to round-trip through the frontend again.
	SSHProfileID string `json:"sshProfileId,omitempty"`
}

// auditTarget is one (IP, owning device) pair — a device with two
// ip_addresses becomes two targets that share the same device/customer/
// dealer labels, since the report is about IPs, not devices. isDomestic is
// auto-detected once at flatten time (see isDomesticIP) and picks which
// dial-timeout profile (and therefore burst size) this target's own probes
// use — it's never set by the caller.
type auditTarget struct {
	ip           string
	deviceName   string
	customerName string
	dealerName   string
	isDomestic   bool
}

type AuditTargetResult struct {
	IP           string `json:"ip"`
	DeviceName   string `json:"deviceName"`
	CustomerName string `json:"customerName"`
	DealerName   string `json:"dealerName"`
	OpenPorts    []int  `json:"openPorts"`
	IsDomestic   bool   `json:"isDomestic"`
	// OpenPortsLocal/OpenPortsRemote are only populated for "dual" origin
	// runs, where every target is scanned from BOTH vantage points at once
	// (see runDualAudit) instead of being split one-or-the-other by
	// isDomestic like "hybrid" does — the point being to compare whether a
	// port looks open from inside Turkey vs. from the SSH-connected
	// server. OpenPorts itself is left as the union of both in that mode,
	// so anything that only checks OpenPorts (older report code, the CSV
	// export) still shows a target as "has open ports" correctly.
	OpenPortsLocal  []int `json:"openPortsLocal,omitempty"`
	OpenPortsRemote []int `json:"openPortsRemote,omitempty"`
}

type BulkPortAuditResult struct {
	Targets      []AuditTargetResult `json:"targets"`
	PortsScanned int                 `json:"portsScanned"`
}

// BulkAuditEvent is one message of a running audit's stream. Whether the
// scan is running locally or over SSH, the events emitted are identical in
// shape — the frontend never needs to know which origin produced them.
type BulkAuditEvent struct {
	Type       string               `json:"type"` // "started" | "progress" | "port_open" | "throughput" | "done" | "stopped" | "error"
	PortsDone  int                  `json:"portsDone,omitempty"`
	PortsTotal int                  `json:"portsTotal,omitempty"`
	IP         string               `json:"ip,omitempty"`
	Port       int                  `json:"port,omitempty"`
	DeviceName string               `json:"deviceName,omitempty"`
	Result     *BulkPortAuditResult `json:"result,omitempty"`
	Code       string               `json:"code,omitempty"`
	Message    string               `json:"message,omitempty"`
	// BytesPerSec is only set on "throughput" events — actual bytes read
	// off the SSH session's stdout pipe in the last ~1s window. This is
	// the one number that proves the SSH tunnel itself is alive and
	// actively moving data, independent of the scan's own port-count
	// progress (which can legitimately sit still between finds — the
	// connection carrying it hasn't).
	// Deliberately no "omitempty": 0 is a real, common, meaningful value
	// here (the connection is alive but idle between finds) — omitting the
	// field would drop it from the JSON entirely, leaving the frontend
	// with "undefined" instead of 0 and turning any arithmetic on it
	// (e.g. formatting bytes/sec) into NaN. Same pitfall OpenPorts already
	// guards against below, just for a number instead of a slice.
	BytesPerSec int64 `json:"bytesPerSec"`
	// Source is set on "progress"/"port_open" events in "hybrid"/"dual"
	// origin runs — "local" or "remote", identifying which half of the
	// split a progress reading or a found port came from (progress is
	// reported separately per half rather than combined into one
	// misleading number, since the two run at different per-target-average
	// rates; port_open is tagged so the UI can show where each result came
	// from). "throughput" events are only ever emitted for the SSH half,
	// so Source is always "remote" there. Also set on "error" events raised
	// by one half of a hybrid/dual run (see errorEvent) — that kind of
	// error is non-fatal to the job as a whole, unlike a Source-less
	// "error" event, which ends the run. Empty in every other scenario.
	Source string `json:"source,omitempty"`
}

// BulkPortAuditService holds pending jobs (created via CreateJob, consumed
// exactly once via RunJob) keyed by a random ID — the same "register, then
// a separate connection streams it" split Mail Sender's session model
// uses, needed here because the request body (a device list) can be too
// large to put in a GET query string the way other SSE panels do.
type BulkPortAuditService struct {
	mu              sync.Mutex
	jobs            map[string]BulkPortAuditRequest
	calibrationJobs map[string]BulkPortAuditRequest
	sshProfiles     *SSHProfileService
	// activeSSH is the one persistent connection established via
	// ConnectSSH ("Bağlantıyı Kur") — see remote_scan_ssh.go. Real scan
	// jobs and calibration runs both borrow it (see acquireSSHClient)
	// instead of dialing their own when it matches the request's
	// host/port/username, so the user only pays the connect/auth cost
	// once and the same tunnel is reused until they disconnect.
	activeSSH *activeSSHConnection
}

func NewBulkPortAuditService(sshProfiles *SSHProfileService) *BulkPortAuditService {
	return &BulkPortAuditService{
		jobs:            make(map[string]BulkPortAuditRequest),
		calibrationJobs: make(map[string]BulkPortAuditRequest),
		sshProfiles:     sshProfiles,
	}
}

// resolveSSHProfile fills req's SSH* fields (including the decrypted
// secret) from a saved profile when SSHProfileID is set — a no-op
// otherwise. Shared by CreateJob and TestSSHConnection so both accept
// either a saved profile or raw ad-hoc SSH fields identically.
func (s *BulkPortAuditService) resolveSSHProfile(ctx context.Context, req *BulkPortAuditRequest) error {
	if req.SSHProfileID == "" {
		return nil
	}
	host, port, username, authMode, secret, err := s.sshProfiles.resolveSecret(ctx, req.SSHProfileID)
	if err != nil {
		return err
	}
	req.SSHHost = host
	req.SSHPort = port
	req.SSHUsername = username
	req.SSHAuthMode = authMode
	if authMode == "password" {
		req.SSHPassword = secret
	} else {
		req.SSHPrivateKey = secret
	}
	return nil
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
func (s *BulkPortAuditService) CreateJob(ctx context.Context, req BulkPortAuditRequest) (jobID string, targetCount int, portsTotal int, err error) {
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

	if req.Origin != "local" && req.Origin != "ssh" && req.Origin != "hybrid" && req.Origin != "dual" {
		return "", 0, 0, subnet.CodeError{Code: "INVALID_PORT_MODE", Err: errors.New("origin must be \"local\", \"ssh\", \"hybrid\", or \"dual\"")}
	}
	if req.Origin == "ssh" || req.Origin == "hybrid" || req.Origin == "dual" {
		if err := s.resolveSSHProfile(ctx, &req); err != nil {
			return "", 0, 0, err
		}
		if _, err := validateHost(req.SSHHost); err != nil {
			return "", 0, 0, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: errors.New("a valid SSH host is required")}
		}
	}

	id, err := newAuditJobID()
	if err != nil {
		return "", 0, 0, err
	}
	if req.TargetRateLimit <= 0 {
		req.TargetRateLimit = defaultTargetPortsPerSecond
	}

	if req.DialTimeoutDomesticMs <= 0 {
		req.DialTimeoutDomesticMs = defaultDialTimeoutDomesticMs
	} else if req.DialTimeoutDomesticMs > maxAuditDialTimeoutMs {
		req.DialTimeoutDomesticMs = maxAuditDialTimeoutMs
	} else if req.DialTimeoutDomesticMs < minAuditDialTimeoutMs {
		req.DialTimeoutDomesticMs = minAuditDialTimeoutMs
	}

	if req.DialTimeoutInternationalMs <= 0 {
		req.DialTimeoutInternationalMs = defaultDialTimeoutInternationalMs
	} else if req.DialTimeoutInternationalMs > maxAuditDialTimeoutMs {
		req.DialTimeoutInternationalMs = maxAuditDialTimeoutMs
	} else if req.DialTimeoutInternationalMs < minAuditDialTimeoutMs {
		req.DialTimeoutInternationalMs = minAuditDialTimeoutMs
	}

	// 0 (unset) is left as-is here — it's the "auto-compute from target
	// count and burst size" sentinel, resolved downstream in
	// runLocalAudit/runRemoteSSHAudit once the target count is in scope.
	// Only an explicitly-set positive value gets clamped to a hard range.
	if req.MaxConcurrentDials < 0 {
		req.MaxConcurrentDials = 0
	} else if req.MaxConcurrentDials > maxMaxConcurrentDials {
		req.MaxConcurrentDials = maxMaxConcurrentDials
	} else if req.MaxConcurrentDials > 0 && req.MaxConcurrentDials < minMaxConcurrentDials {
		req.MaxConcurrentDials = minMaxConcurrentDials
	}

	if req.PortRetries < 0 {
		req.PortRetries = defaultPortRetries
	} else if req.PortRetries > maxPortRetries {
		req.PortRetries = maxPortRetries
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
				isDomestic:   isDomesticIP(ip),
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

	switch req.Origin {
	case "ssh":
		return s.runRemoteSSHAudit(ctx, req, targets, ports, events)
	case "hybrid":
		return s.runHybridAudit(ctx, req, targets, ports, events)
	case "dual":
		return s.runDualAudit(ctx, req, targets, ports, events)
	default: // "local"
		domesticTimeout := time.Duration(req.DialTimeoutDomesticMs) * time.Millisecond
		intlTimeout := time.Duration(req.DialTimeoutInternationalMs) * time.Millisecond
		return s.runLocalAudit(ctx, targets, ports, req.TargetRateLimit, domesticTimeout, intlTimeout, req.MaxConcurrentDials, req.PortRetries, events)
	}
}

// runLocalAudit runs one goroutine per target, each moving through its own
// full port list at a fixed pace (portsPerSecond) — the next port is always
// fired on schedule, without waiting for the previous dial to resolve.
// Each dial runs in its own short-lived goroutine and reports its result
// (open or not) whenever it actually completes; a small per-target
// semaphore bounds how many of those dials can be outstanding at once
// (sized so a dial that takes the full configured timeout never has to
// wait for a slot — it's a safety valve against runaway concurrency, not a
// normal-case throttle). This keeps the configured rate accurate even
// against a target where every port is filtered and blocks for the whole
// dial timeout, at the cost of a few connection attempts to one target
// being in flight simultaneously instead of strictly one-at-a-time — still
// far subtler than checking every port at once, just no longer a single
// trickle. Overall throughput still scales with target count, since all
// targets are paced independently and run at the same time.
//
// maxConcurrentDials is a separate, job-wide ceiling on top of the
// per-target burst limit: with many targets each running their own small
// burst, the combined total could otherwise exceed what the local machine
// can comfortably handle (sockets, ephemeral ports), which shows up as the
// whole run slowing down rather than speeding up. portRetries gives an
// ambiguous ("filtered") result extra attempts before it's accepted as
// final; "open"/"closed" (connection refused) are never retried.
//
// dialTimeout — and therefore burst size — is picked per target from
// domesticTimeout/intlTimeout based on that target's auto-detected
// isDomestic flag, since a domestic (low-RTT) target can use a much
// shorter timeout than an international one without misreporting slow
// but genuinely open ports. Once a target has fired every one of its
// ports, it simply waits (no separate deadline) for its own probes to
// finish before contributing to the final result.
//
// runLocalAudit is a thin wrapper around runLocalAuditCore that owns this
// run's "done"/"stopped" lifecycle events — used as-is for a plain
// "local" origin job. runHybridAudit calls the core directly instead,
// since in a hybrid run neither half gets to unilaterally decide the
// whole job is done.
func (s *BulkPortAuditService) runLocalAudit(ctx context.Context, targets []auditTarget, ports []int, portsPerSecond float64, domesticTimeout time.Duration, intlTimeout time.Duration, maxConcurrentDials int, portRetries int, events chan<- BulkAuditEvent) error {
	openPorts, err := s.runLocalAuditCore(ctx, targets, ports, portsPerSecond, domesticTimeout, intlTimeout, maxConcurrentDials, portRetries, events)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		events <- BulkAuditEvent{Type: "stopped"}
		return nil
	}
	events <- BulkAuditEvent{Type: "done", Result: buildAuditResult(targets, openPorts, len(ports))}
	return nil
}

func (s *BulkPortAuditService) runLocalAuditCore(ctx context.Context, targets []auditTarget, ports []int, portsPerSecond float64, domesticTimeout time.Duration, intlTimeout time.Duration, maxConcurrentDials int, portRetries int, events chan<- BulkAuditEvent) (map[string][]int, error) {
	if portsPerSecond <= 0 {
		portsPerSecond = defaultTargetPortsPerSecond
	}
	if domesticTimeout <= 0 {
		domesticTimeout = defaultDialTimeoutDomesticMs * time.Millisecond
	}
	if intlTimeout <= 0 {
		intlTimeout = defaultDialTimeoutInternationalMs * time.Millisecond
	}
	interval := time.Duration(float64(time.Second) / portsPerSecond)
	dialTimeoutFor := func(t auditTarget) time.Duration {
		if t.isDomestic {
			return domesticTimeout
		}
		return intlTimeout
	}
	maxInFlightFor := func(dt time.Duration) int {
		return int(math.Ceil(float64(dt)/float64(interval))) + 4
	}
	if maxConcurrentDials <= 0 {
		// Auto: exactly as much room as the already-configured rate/timeout
		// legitimately need across every target — no extra throttling on
		// top of what the user already asked for. Still clamped to
		// maxMaxConcurrentDials afterwards (see that constant's comment) —
		// that clamp is a real OS socket-exhaustion limit, not an
		// arbitrary "detection risk" cap, so it applies here too, not just
		// to an explicitly-set value.
		sum := 0
		for _, t := range targets {
			sum += maxInFlightFor(dialTimeoutFor(t))
		}
		maxConcurrentDials = sum
		if maxConcurrentDials > maxMaxConcurrentDials {
			maxConcurrentDials = maxMaxConcurrentDials
		}
	}
	globalSem := make(chan struct{}, maxConcurrentDials)

	openPorts := make(map[string][]int) // ip -> open ports found so far
	var mu sync.Mutex
	var doneChecks int64

	progressDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(auditProgressInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				done := atomic.LoadInt64(&doneChecks)
				events <- BulkAuditEvent{Type: "progress", PortsDone: int(done / int64(len(targets))), PortsTotal: len(ports)}
			case <-progressDone:
				return
			}
		}
	}()

	var wg sync.WaitGroup
	for _, target := range targets {
		wg.Add(1)
		go func(target auditTarget) {
			defer wg.Done()
			dialTimeout := dialTimeoutFor(target)
			maxInFlight := maxInFlightFor(dialTimeout)
			sem := make(chan struct{}, maxInFlight)
			var probesWG sync.WaitGroup
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
		portLoop:
			for i, port := range ports {
				if ctx.Err() != nil {
					break
				}
				select {
				case sem <- struct{}{}:
				case <-ctx.Done():
					break portLoop
				}
				probesWG.Add(1)
				go func(port int) {
					defer probesWG.Done()
					defer func() { <-sem }()
					status := "filtered"
					for attempt := 0; attempt <= portRetries; attempt++ {
						if ctx.Err() != nil {
							return
						}
						select {
						case globalSem <- struct{}{}:
						case <-ctx.Done():
							return
						}
						status = dialPort(ctx, dialTimeout, target.ip, port)
						<-globalSem
						if status != "filtered" {
							break
						}
					}
					if status == "open" {
						mu.Lock()
						openPorts[target.ip] = append(openPorts[target.ip], port)
						mu.Unlock()
						events <- BulkAuditEvent{Type: "port_open", IP: target.ip, Port: port, DeviceName: target.deviceName}
					}
					atomic.AddInt64(&doneChecks, 1)
				}(port)

				// The next port always fires on schedule — never waiting
				// for the dial just launched to resolve. maxInFlight is
				// the only thing that can ever delay this tick, and it's
				// sized so that never happens in the normal case (see the
				// comment on runLocalAudit).
				if i < len(ports)-1 {
					select {
					case <-ctx.Done():
					case <-ticker.C:
					}
				}
			}
			probesWG.Wait()
		}(target)
	}
	wg.Wait()
	close(progressDone)

	return openPorts, nil
}

// runHybridAudit splits targets by their auto-detected isDomestic flag and
// runs both halves at once — domestic targets through this machine's own
// dialer (runLocalAuditCore), international ones through the configured
// SSH server (runRemoteSSHAuditCore) — exactly why both engines exist in
// the first place: keep domestic traffic on the local network and route
// international traffic through a server that isn't the company's own IP.
// Neither half owns the job's "done"/"stopped" lifecycle (that would race
// against the other); this function does, once both have finished.
//
// The two halves' "progress" events are forwarded separately (tagged via
// BulkAuditEvent.Source) rather than combined into one number — each is
// already an average-per-target figure over a different target count, so
// adding them together would misrepresent both.
func (s *BulkPortAuditService) runHybridAudit(ctx context.Context, req BulkPortAuditRequest, targets []auditTarget, ports []int, events chan<- BulkAuditEvent) error {
	var domesticTargets, internationalTargets []auditTarget
	for _, t := range targets {
		if t.isDomestic {
			domesticTargets = append(domesticTargets, t)
		} else {
			internationalTargets = append(internationalTargets, t)
		}
	}

	var wg sync.WaitGroup
	var localOpenPorts, remoteOpenPorts map[string][]int
	remoteStopped := false

	// The remote half is started FIRST, and the local half waits for its
	// SSH connect+dispatch to finish (see remoteReady) before launching —
	// otherwise both halves hit the network in the same instant, and a
	// local scan's own burst of concurrent outbound connections (hundreds/
	// thousands right away on a "Full Ports" run) can starve this
	// machine's own network stack badly enough to delay the SSH
	// handshake for as long as the local scan keeps hammering it. That
	// looks exactly like "waits for local to finish before starting SSH"
	// even though nothing here actually serializes them — see
	// runRemoteSSHAuditCore's ready parameter for the full explanation.
	var remoteReady chan struct{}
	if len(internationalTargets) > 0 {
		remoteReady = make(chan struct{})
		remoteEvents := make(chan BulkAuditEvent, 64)
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer close(remoteEvents)
			var remoteErr error
			remoteOpenPorts, remoteStopped, remoteErr = s.runRemoteSSHAuditCore(ctx, req, internationalTargets, ports, remoteEvents, remoteReady)
			if remoteErr != nil {
				events <- errorEvent(remoteErr, "remote")
			}
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ev := range remoteEvents {
				if ev.Type == "progress" || ev.Type == "port_open" {
					ev.Source = "remote"
				}
				events <- ev
			}
		}()

		select {
		case <-remoteReady:
		case <-time.After(15 * time.Second):
		case <-ctx.Done():
		}
	}

	if len(domesticTargets) > 0 {
		localEvents := make(chan BulkAuditEvent, 64)
		domesticTimeout := time.Duration(req.DialTimeoutDomesticMs) * time.Millisecond
		intlTimeout := time.Duration(req.DialTimeoutInternationalMs) * time.Millisecond
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer close(localEvents)
			var localErr error
			localOpenPorts, localErr = s.runLocalAuditCore(ctx, domesticTargets, ports, req.TargetRateLimit, domesticTimeout, intlTimeout, req.MaxConcurrentDials, req.PortRetries, localEvents)
			if localErr != nil {
				events <- errorEvent(localErr, "local")
			}
		}()
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ev := range localEvents {
				if ev.Type == "progress" || ev.Type == "port_open" {
					ev.Source = "local"
				}
				events <- ev
			}
		}()
	}

	wg.Wait()

	if ctx.Err() != nil || remoteStopped {
		events <- BulkAuditEvent{Type: "stopped"}
		return nil
	}

	// A failure on one side (already reported above, as it happened) does
	// not fail the whole job — the result below is simply built from
	// whatever WAS gathered, same as if that side had found zero open
	// ports.
	merged := make(map[string][]int, len(localOpenPorts)+len(remoteOpenPorts))
	for ip, p := range localOpenPorts {
		merged[ip] = p
	}
	for ip, p := range remoteOpenPorts {
		merged[ip] = p
	}

	events <- BulkAuditEvent{Type: "done", Result: buildAuditResult(targets, merged, len(ports))}
	return nil
}

// errorEvent turns a service-layer error into a non-fatal, source-tagged
// "error" event — used when one half of a hybrid/dual run fails but the
// job as a whole continues (see runHybridAudit/runDualAudit). Mirrors
// apiErrorFromErr's subnet.CodeError unwrapping (that helper lives in the
// httpapi package and isn't reachable from here).
func errorEvent(err error, source string) BulkAuditEvent {
	var coded subnet.CodeError
	if errors.As(err, &coded) {
		return BulkAuditEvent{Type: "error", Code: coded.Code, Message: coded.Error(), Source: source}
	}
	return BulkAuditEvent{Type: "error", Code: "INTERNAL_ERROR", Message: err.Error(), Source: source}
}

// runDualAudit scans every target from BOTH vantage points at once — the
// full target list goes to runLocalAuditCore AND to runRemoteSSHAuditCore
// unmodified, rather than being partitioned by isDomestic like
// runHybridAudit does. The point is comparison: is this port open as seen
// from this machine's own network vs. as seen from the SSH-connected
// server, for the exact same targets — useful when a firewall/WAF rule
// behaves differently depending on where the connection comes from, which
// splitting by domestic/international can never reveal (each target only
// ever gets checked from the one side hybrid mode assigns it to).
//
// Same "neither half owns done/stopped" structure as runHybridAudit, for
// the same reason (that would race against the other half).
func (s *BulkPortAuditService) runDualAudit(ctx context.Context, req BulkPortAuditRequest, targets []auditTarget, ports []int, events chan<- BulkAuditEvent) error {
	var wg sync.WaitGroup
	var localOpenPorts, remoteOpenPorts map[string][]int
	remoteStopped := false

	// Remote goes first, local waits for it to finish connecting/dispatching
	// (remoteReady) before starting — see runHybridAudit's identical
	// comment and runRemoteSSHAuditCore's ready parameter for why: a local
	// scan's own burst of concurrent connections can otherwise starve this
	// machine's own network stack badly enough to stall the SSH handshake
	// for as long as local keeps hammering it, which looks exactly like
	// "SSH waits for local to finish" even though nothing serializes them.
	remoteReady := make(chan struct{})
	remoteEvents := make(chan BulkAuditEvent, 64)
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(remoteEvents)
		var remoteErr error
		remoteOpenPorts, remoteStopped, remoteErr = s.runRemoteSSHAuditCore(ctx, req, targets, ports, remoteEvents, remoteReady)
		if remoteErr != nil {
			events <- errorEvent(remoteErr, "remote")
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		for ev := range remoteEvents {
			if ev.Type == "progress" || ev.Type == "port_open" {
				ev.Source = "remote"
			}
			events <- ev
		}
	}()

	select {
	case <-remoteReady:
	case <-time.After(15 * time.Second):
	case <-ctx.Done():
	}

	localEvents := make(chan BulkAuditEvent, 64)
	domesticTimeout := time.Duration(req.DialTimeoutDomesticMs) * time.Millisecond
	intlTimeout := time.Duration(req.DialTimeoutInternationalMs) * time.Millisecond
	wg.Add(1)
	go func() {
		defer wg.Done()
		defer close(localEvents)
		var localErr error
		localOpenPorts, localErr = s.runLocalAuditCore(ctx, targets, ports, req.TargetRateLimit, domesticTimeout, intlTimeout, req.MaxConcurrentDials, req.PortRetries, localEvents)
		// Reported the moment it happens, not after wg.Wait() below —
		// otherwise a fast failure here sits invisible until the OTHER
		// side (which can run for minutes on a large port range) finishes,
		// making a genuinely broken/dead side look like it's just idle
		// instead of telling the user right away.
		if localErr != nil {
			events <- errorEvent(localErr, "local")
		}
	}()
	wg.Add(1)
	go func() {
		defer wg.Done()
		for ev := range localEvents {
			if ev.Type == "progress" || ev.Type == "port_open" {
				ev.Source = "local"
			}
			events <- ev
		}
	}()

	wg.Wait()

	if ctx.Err() != nil || remoteStopped {
		events <- BulkAuditEvent{Type: "stopped"}
		return nil
	}

	// A failure on one side (already reported above, as it happened) does
	// not fail the whole job — the result below is simply built from
	// whatever WAS gathered, same as if that side had found zero open
	// ports.
	events <- BulkAuditEvent{Type: "done", Result: buildDualAuditResult(targets, localOpenPorts, remoteOpenPorts, len(ports))}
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
			IsDomestic:   target.isDomestic,
		})
	}
	return result
}

// buildDualAuditResult is buildAuditResult's counterpart for "dual" origin
// runs: each target carries its local-side and remote-side open ports
// separately (OpenPortsLocal/OpenPortsRemote), plus their union in
// OpenPorts so anything that only reads that field (CSV export, the
// "has open ports" report filter) still works without knowing about dual
// mode specifically.
func buildDualAuditResult(targets []auditTarget, localOpen, remoteOpen map[string][]int, portsScanned int) *BulkPortAuditResult {
	result := &BulkPortAuditResult{PortsScanned: portsScanned}
	for _, target := range targets {
		local := localOpen[target.ip]
		if local == nil {
			local = []int{}
		}
		remote := remoteOpen[target.ip]
		if remote == nil {
			remote = []int{}
		}
		union := dedupeInts(append(append([]int{}, local...), remote...))
		sort.Ints(union)

		result.Targets = append(result.Targets, AuditTargetResult{
			IP:              target.ip,
			DeviceName:      target.deviceName,
			CustomerName:    target.customerName,
			DealerName:      target.dealerName,
			OpenPorts:       union,
			IsDomestic:      target.isDomestic,
			OpenPortsLocal:  local,
			OpenPortsRemote: remote,
		})
	}
	return result
}
