package service

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/ssh"

	"go-ip-calculator/backend/internal/domain/subnet"
	"go-ip-calculator/backend/internal/service/agentbin"
)

const sshDialTimeout = 10 * time.Second

// countingReader wraps an io.Reader and atomically tracks total bytes read
// through it — used by startThroughputReporter to measure real SSH
// throughput, rather than only the scan's own port-count progress (which
// can legitimately sit still between finds even while the underlying
// connection is fully alive and moving data).
type countingReader struct {
	r     io.Reader
	total int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if n > 0 {
		atomic.AddInt64(&c.total, int64(n))
	}
	return n, err
}

// startThroughputReporter emits one "throughput" event per second — bytes
// read off the SSH session's stdout since the previous tick — until ctx is
// done or the returned stop func is called. This is the number that proves
// to the user the SSH tunnel itself is alive and actively transferring
// data, independent of scan progress.
func startThroughputReporter(ctx context.Context, counter *countingReader, events chan<- BulkAuditEvent) (stop func()) {
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		var last int64
		for {
			select {
			case <-ticker.C:
				current := atomic.LoadInt64(&counter.total)
				events <- BulkAuditEvent{Type: "throughput", BytesPerSec: current - last, Source: "remote"}
				last = current
			case <-done:
				return
			case <-ctx.Done():
				return
			}
		}
	}()
	return func() { close(done) }
}

// remoteScriptLine is one JSON line the generated bash script prints to its
// own stdout — the exact same "port_open"/"progress" shape runLocalAudit's
// events carry, so both origins feed the same translation into
// BulkAuditEvent further down. Progress lines are per-target (IP), since
// each target runs as its own independently-paced loop in the script —
// Go aggregates them the same way runLocalAudit aggregates its own
// per-target goroutines.
type remoteScriptLine struct {
	Type       string `json:"type"`
	IP         string `json:"ip"`
	Port       int    `json:"port"`
	Device     string `json:"device"`
	PortsDone  int    `json:"portsDone"`
	PortsTotal int    `json:"portsTotal"`
}

// runRemoteSSHAudit connects to req.SSHHost and runs a hand-written bash
// script there — no nmap/nc, just bash's own "/dev/tcp/host/port" pseudo-
// device, which is builtin and present on virtually every Linux box. The
// script paces each target independently (see buildRemoteAuditScript),
// the same "slow trickle per target, run all targets at once" approach
// runLocalAudit uses — the script's stdout is read line-by-line as it
// runs and translated into the same BulkAuditEvent shape, so the frontend
// can't tell (and doesn't need to know) which origin actually produced them.
func (s *BulkPortAuditService) runRemoteSSHAudit(ctx context.Context, req BulkPortAuditRequest, targets []auditTarget, ports []int, events chan<- BulkAuditEvent) error {
	openPorts, stopped, err := s.runRemoteSSHAuditCore(ctx, req, targets, ports, events, nil)
	if err != nil {
		return err
	}
	if stopped {
		events <- BulkAuditEvent{Type: "stopped"}
		return nil
	}
	events <- BulkAuditEvent{Type: "done", Result: buildAuditResult(targets, openPorts, len(ports))}
	return nil
}

// remoteAgentPath is where the embedded scan agent (agentbin.LinuxAMD64) is
// deployed on the SSH server. Deliberately NOT under /tmp — on many distros
// (Ubuntu's systemd-tmpfiles among them) that directory is wiped on reboot
// or on a schedule, which would silently undo the deployment on a server
// whose only real job is running this agent. ~/.local/bin is the standard
// XDG location for a user-installed binary: it survives reboots like any
// other file, and — unlike /opt or /usr/local — never needs root/sudo to
// write to, since it's just a normal file under the SSH user's own home
// directory. ensureRemoteAgent creates it (mkdir -p) if it doesn't exist
// yet; after that, redeployment only happens when the embedded binary's
// hash actually changes (see ensureRemoteAgent), not on every job.
const remoteAgentPath = "$HOME/.local/bin/bulkaudit-agent"

// runRemoteSSHAuditCore does the actual SSH connect/run/parse work without
// owning the "done"/"stopped" lifecycle events — runRemoteSSHAudit (a plain
// "ssh" origin job) wraps this and emits those; runHybridAudit calls this
// directly instead, since in a hybrid run neither half unilaterally decides
// the whole job is done.
//
// It prefers deploying and running the compiled agent binary
// (runRemoteSSHAuditCoreAgent) — bash has to fork a new OS process for
// every single port dial, which is real, measurable overhead at the port
// counts a full-range audit scans (a 2000-port loopback benchmark during
// development: ~12s for the bash script vs. ~3.4s for the agent on the
// same box). That only works on a linux/amd64 server though, so if
// deploying the agent fails for any reason (wrong architecture, no write
// access to /tmp, ...) this transparently falls back to the portable bash
// script instead of failing the whole job.
//
// ready, if non-nil, is closed the moment the remote job is actually
// dispatched (SSH connected, agent/script started, job written) — see
// runDualAudit/runHybridAudit, which hold off starting the LOCAL half
// until this fires. Without that, both halves launching in the same
// instant means the local scan's own burst of concurrent outbound
// connections (which can be in the hundreds/thousands right from the
// start on a "Full Ports" run) competes with the SSH handshake for this
// machine's own network stack — on a loaded/consumer machine that can
// genuinely starve the SSH connection for as long as the local scan is
// hammering the network, which looks exactly like "it waits for local to
// finish before starting SSH" even though nothing in the code actually
// serializes them.
func (s *BulkPortAuditService) runRemoteSSHAuditCore(ctx context.Context, req BulkPortAuditRequest, targets []auditTarget, ports []int, events chan<- BulkAuditEvent, ready chan<- struct{}) (openPorts map[string][]int, stopped bool, err error) {
	client, owned, err := s.acquireSSHClient(req)
	if err != nil {
		return nil, false, err
	}
	if owned {
		defer client.Close()
	}

	if agentErr := ensureRemoteAgent(client); agentErr == nil {
		openPorts, stopped, err = runRemoteSSHAuditCoreAgent(ctx, client, req, targets, ports, events, ready)
	} else {
		openPorts, stopped, err = runRemoteSSHAuditCoreBash(ctx, client, req, targets, ports, events, ready)
	}
	if err != nil && !owned {
		// The persistent connection may have died underneath us (server
		// rebooted, network dropped) — evict it so the next job or
		// calibration run dials a fresh one instead of repeatedly failing
		// against a dead client until the user notices and manually
		// reconnects.
		s.evictActiveSSHClient(client)
	}
	return openPorts, stopped, err
}

// ensureRemoteAgent uploads agentbin.LinuxAMD64 to remoteAgentPath if it
// isn't already there with a matching hash — checking first means a
// server scanned repeatedly (the normal case) only pays the ~2.6MB upload
// once, not on every job.
func ensureRemoteAgent(client *ssh.Client) error {
	sum := sha256.Sum256(agentbin.LinuxAMD64)
	wantHash := hex.EncodeToString(sum[:])

	checkSession, err := client.NewSession()
	if err != nil {
		return subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	existingHash, _ := checkSession.CombinedOutput(fmt.Sprintf(`sha256sum "%s" 2>/dev/null | cut -d' ' -f1`, remoteAgentPath))
	checkSession.Close()
	if strings.TrimSpace(string(existingHash)) == wantHash {
		return nil
	}

	uploadSession, err := client.NewSession()
	if err != nil {
		return subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	defer uploadSession.Close()

	stdin, err := uploadSession.StdinPipe()
	if err != nil {
		return subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	// mkdir -p first — ~/.local/bin isn't guaranteed to already exist (it's
	// only conventional, not universal), and this is the one-time setup
	// that makes it a real, permanent install rather than a throwaway file.
	installCmd := fmt.Sprintf(`mkdir -p "$(dirname "%s")" && cat > "%s" && chmod +x "%s"`, remoteAgentPath, remoteAgentPath, remoteAgentPath)
	if err := uploadSession.Start(installCmd); err != nil {
		return subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	if _, err := stdin.Write(agentbin.LinuxAMD64); err != nil {
		return subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	_ = stdin.Close()
	if err := uploadSession.Wait(); err != nil {
		return subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	return nil
}

// agentJobTarget/agentJobSpec mirror remoteagent's own jobSpec/jobTarget —
// duplicated here rather than shared via an import because cmd/remoteagent
// is a separate, deliberately dependency-free binary (see its package doc).
type agentJobTarget struct {
	IP          string `json:"ip"`
	Device      string `json:"device"`
	TimeoutMs   int    `json:"timeoutMs"`
	MaxInflight int    `json:"maxInflight"`
}

type agentJobSpec struct {
	Targets            []agentJobTarget `json:"targets"`
	Ports              []int            `json:"ports"`
	RatePerSec         float64          `json:"ratePerSec"`
	PortRetries        int              `json:"portRetries"`
	MaxConcurrentDials int              `json:"maxConcurrentDials"`
}

// runRemoteSSHAuditCoreAgent runs the already-deployed agent binary over
// one SSH session, feeding it a job spec on stdin and reading its
// newline-delimited JSON events back from stdout — the exact same event
// shape (type/ip/port/device/portsDone/portsTotal) the bash script already
// used, decoded with the same remoteScriptLine type, so the aggregation
// logic below is identical to runRemoteSSHAuditCoreBash's.
func runRemoteSSHAuditCoreAgent(ctx context.Context, client *ssh.Client, req BulkPortAuditRequest, targets []auditTarget, ports []int, events chan<- BulkAuditEvent, ready chan<- struct{}) (openPorts map[string][]int, stopped bool, err error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, false, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	defer session.Close()

	stdin, err := session.StdinPipe()
	if err != nil {
		return nil, false, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return nil, false, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}

	if err := session.Start(remoteAgentPath); err != nil {
		return nil, false, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}

	rate := req.TargetRateLimit
	if rate <= 0 {
		rate = defaultTargetPortsPerSecond
	}
	domesticMs := req.DialTimeoutDomesticMs
	if domesticMs <= 0 {
		domesticMs = defaultDialTimeoutDomesticMs
	}
	intlMs := req.DialTimeoutInternationalMs
	if intlMs <= 0 {
		intlMs = defaultDialTimeoutInternationalMs
	}
	delaySeconds := 1 / rate
	maxInFlightFor := func(timeoutMs int) int {
		return int(math.Ceil((float64(timeoutMs)/1000.0)/delaySeconds)) + 4
	}
	portRetries := req.PortRetries
	if portRetries < 0 {
		portRetries = defaultPortRetries
	}

	job := agentJobSpec{Ports: ports, RatePerSec: rate, PortRetries: portRetries}
	sumInflight := 0
	for _, t := range targets {
		timeoutMs := intlMs
		if t.isDomestic {
			timeoutMs = domesticMs
		}
		inflight := maxInFlightFor(timeoutMs)
		sumInflight += inflight
		job.Targets = append(job.Targets, agentJobTarget{IP: t.ip, Device: t.deviceName, TimeoutMs: timeoutMs, MaxInflight: inflight})
	}
	job.MaxConcurrentDials = req.MaxConcurrentDials
	if job.MaxConcurrentDials <= 0 {
		job.MaxConcurrentDials = sumInflight
		if job.MaxConcurrentDials > maxMaxConcurrentDials {
			job.MaxConcurrentDials = maxMaxConcurrentDials
		}
	}

	jobBytes, err := json.Marshal(job)
	if err != nil {
		return nil, false, err
	}
	go func() {
		_, _ = stdin.Write(jobBytes)
		_ = stdin.Close()
	}()
	// SSH connect + agent exec + job dispatch is done — safe for the local
	// half (if any) to start now without the two competing over this
	// machine's own network stack during SSH's initial handshake.
	if ready != nil {
		close(ready)
	}

	stopped = false
	go func() {
		<-ctx.Done()
		stopped = true
		_ = session.Signal(ssh.SIGINT)
		_ = session.Close()
	}()

	openPorts = make(map[string][]int)
	portsDoneByIP := make(map[string]int)
	var mu sync.Mutex

	counted := &countingReader{r: stdout}
	stopThroughput := startThroughputReporter(ctx, counted, events)
	defer stopThroughput()

	scanner := bufio.NewScanner(counted)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var parsed remoteScriptLine
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			continue
		}
		switch parsed.Type {
		case "port_open":
			mu.Lock()
			openPorts[parsed.IP] = append(openPorts[parsed.IP], parsed.Port)
			mu.Unlock()
			events <- BulkAuditEvent{Type: "port_open", IP: parsed.IP, Port: parsed.Port, DeviceName: parsed.Device}
		case "progress":
			mu.Lock()
			portsDoneByIP[parsed.IP] = parsed.PortsDone
			sum := 0
			for _, d := range portsDoneByIP {
				sum += d
			}
			mu.Unlock()
			events <- BulkAuditEvent{Type: "progress", PortsDone: sum / len(targets), PortsTotal: parsed.PortsTotal}
		}
	}

	_ = session.Wait()

	return openPorts, stopped, nil
}

// runRemoteSSHAuditCoreBash is the portable fallback for a non-linux/amd64
// SSH server (or one where deploying the agent binary otherwise failed):
// no compiled binary, just bash's own "/dev/tcp/host/port" pseudo-device,
// present on virtually every Linux box's bash.
func runRemoteSSHAuditCoreBash(ctx context.Context, client *ssh.Client, req BulkPortAuditRequest, targets []auditTarget, ports []int, events chan<- BulkAuditEvent, ready chan<- struct{}) (openPorts map[string][]int, stopped bool, err error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, false, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	defer session.Close()

	stdin, err := session.StdinPipe()
	if err != nil {
		return nil, false, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return nil, false, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}

	if err := session.Start("bash"); err != nil {
		return nil, false, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}

	rate := req.TargetRateLimit
	if rate <= 0 {
		rate = defaultTargetPortsPerSecond
	}
	domesticMs := req.DialTimeoutDomesticMs
	if domesticMs <= 0 {
		domesticMs = defaultDialTimeoutDomesticMs
	}
	intlMs := req.DialTimeoutInternationalMs
	if intlMs <= 0 {
		intlMs = defaultDialTimeoutInternationalMs
	}
	domesticTimeoutSeconds := float64(domesticMs) / 1000.0
	intlTimeoutSeconds := float64(intlMs) / 1000.0
	delaySeconds := 1 / rate
	maxInFlightFor := func(timeoutSeconds float64) int {
		return int(math.Ceil(timeoutSeconds/delaySeconds)) + 4
	}
	portRetries := req.PortRetries
	if portRetries < 0 {
		portRetries = defaultPortRetries
	}
	maxConcurrentDials := req.MaxConcurrentDials
	if maxConcurrentDials <= 0 {
		// Same "auto, no extra throttling" default as runLocalAudit — sum
		// each target's own burst size (domestic vs international), then
		// clamp to maxMaxConcurrentDials (a real fd/socket-exhaustion
		// limit on the remote box too, not just this one — see that
		// constant's comment).
		sum := 0
		for _, t := range targets {
			ts := intlTimeoutSeconds
			if t.isDomestic {
				ts = domesticTimeoutSeconds
			}
			sum += maxInFlightFor(ts)
		}
		maxConcurrentDials = sum
		if maxConcurrentDials > maxMaxConcurrentDials {
			maxConcurrentDials = maxMaxConcurrentDials
		}
	}
	script := buildRemoteAuditScript(targets, ports, req.PortMode, rate, domesticTimeoutSeconds, intlTimeoutSeconds, maxConcurrentDials, portRetries)
	go func() {
		_, _ = stdin.Write([]byte(script))
		_ = stdin.Close()
	}()
	if ready != nil {
		close(ready)
	}

	// A cancelled context (client closed the stream) signals the remote
	// script to stop the same way Ctrl-C would, rather than leaving it
	// running on the remote box after we've stopped listening.
	stopped = false
	go func() {
		<-ctx.Done()
		stopped = true
		_ = session.Signal(ssh.SIGINT)
		_ = session.Close()
	}()

	openPorts = make(map[string][]int)
	portsDoneByIP := make(map[string]int)
	var mu sync.Mutex

	counted := &countingReader{r: stdout}
	stopThroughput := startThroughputReporter(ctx, counted, events)
	defer stopThroughput()

	scanner := bufio.NewScanner(counted)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var parsed remoteScriptLine
		if err := json.Unmarshal([]byte(line), &parsed); err != nil {
			continue // a stray non-JSON line from the remote shell shouldn't kill the whole audit
		}
		switch parsed.Type {
		case "port_open":
			mu.Lock()
			openPorts[parsed.IP] = append(openPorts[parsed.IP], parsed.Port)
			mu.Unlock()
			events <- BulkAuditEvent{Type: "port_open", IP: parsed.IP, Port: parsed.Port, DeviceName: parsed.Device}
		case "progress":
			mu.Lock()
			portsDoneByIP[parsed.IP] = parsed.PortsDone
			sum := 0
			for _, d := range portsDoneByIP {
				sum += d
			}
			mu.Unlock()
			events <- BulkAuditEvent{Type: "progress", PortsDone: sum / len(targets), PortsTotal: parsed.PortsTotal}
		}
	}

	_ = session.Wait() // exit status is uninteresting here — SIGINT on cancel legitimately makes this non-zero

	return openPorts, stopped, nil
}

func buildSSHClientConfig(req BulkPortAuditRequest) (*ssh.ClientConfig, error) {
	var auth ssh.AuthMethod
	switch req.SSHAuthMode {
	case "password":
		auth = ssh.Password(req.SSHPassword)
	case "key":
		signer, err := ssh.ParsePrivateKey([]byte(req.SSHPrivateKey))
		if err != nil {
			return nil, subnet.CodeError{Code: "SSH_AUTH_FAILED", Err: errors.New("could not parse the private key")}
		}
		auth = ssh.PublicKeys(signer)
	default:
		return nil, subnet.CodeError{Code: "SSH_AUTH_FAILED", Err: errors.New("sshAuthMode must be \"password\" or \"key\"")}
	}

	return &ssh.ClientConfig{
		User:    req.SSHUsername,
		Auth:    []ssh.AuthMethod{auth},
		Timeout: sshDialTimeout,
		// There's no known-hosts entry for a server the user just spun up
		// minutes ago, so host key verification is intentionally skipped —
		// this is called out explicitly in BulkPortAuditInfo.vue as a
		// "only point this at your own server" caveat, the same posture
		// Mail Sender/Receiver take toward STARTTLS/AUTH being out of scope.
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}, nil
}

// dialSSHClient builds the client config and connects — shared by
// runRemoteSSHAudit (which goes on to open a session) and TestSSHConnection
// (which just checks the connection works and closes it).
func dialSSHClient(req BulkPortAuditRequest) (*ssh.Client, error) {
	config, err := buildSSHClientConfig(req)
	if err != nil {
		return nil, err
	}

	port := req.SSHPort
	if port == 0 {
		port = 22
	}
	addr := fmt.Sprintf("%s:%d", req.SSHHost, port)

	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	return client, nil
}

// TestSSHConnection is the "Bağlantıyı Kur" (test connection) action —
// it connects and authenticates exactly like runRemoteSSHAudit's first
// step, but never opens a session or runs the scan script, and closes the
// connection immediately. req can carry either a saved SSHProfileID or raw
// ad-hoc SSH* fields, same as CreateJob.
func (s *BulkPortAuditService) TestSSHConnection(ctx context.Context, req BulkPortAuditRequest) error {
	if err := s.resolveSSHProfile(ctx, &req); err != nil {
		return err
	}
	client, err := dialSSHClient(req)
	if err != nil {
		return err
	}
	return client.Close()
}

// activeSSHConnection is the one persistent SSH connection a user can hold
// open via ConnectSSH — key is sshConnKey(req) (host:port:username), used
// to check whether a later job/calibration request is actually talking to
// the same server before reusing it.
type activeSSHConnection struct {
	client *ssh.Client
	key    string
}

func sshConnKey(req BulkPortAuditRequest) string {
	port := req.SSHPort
	if port == 0 {
		port = 22
	}
	return fmt.Sprintf("%s:%d:%s", req.SSHHost, port, req.SSHUsername)
}

// ConnectSSH is the persistent version of "Bağlantıyı Kur": unlike
// TestSSHConnection, the connection it opens is kept alive on the service
// and reused by every scan job and calibration run that targets the same
// host/port/username, until DisconnectSSH closes it (or it's found dead
// and evicted — see evictActiveSSHClient). Replaces any previous
// persistent connection rather than stacking them.
func (s *BulkPortAuditService) ConnectSSH(ctx context.Context, req BulkPortAuditRequest) error {
	if err := s.resolveSSHProfile(ctx, &req); err != nil {
		return err
	}
	client, err := dialSSHClient(req)
	if err != nil {
		return err
	}

	s.mu.Lock()
	previous := s.activeSSH
	s.activeSSH = &activeSSHConnection{client: client, key: sshConnKey(req)}
	s.mu.Unlock()
	if previous != nil {
		_ = previous.client.Close()
	}
	return nil
}

// DisconnectSSH closes the persistent connection established by ConnectSSH,
// if any — a no-op if nothing is connected. Called from the "Bağlantıyı
// Kes" button and from "İptal" while a job is using the persistent
// connection.
func (s *BulkPortAuditService) DisconnectSSH() {
	s.mu.Lock()
	conn := s.activeSSH
	s.activeSSH = nil
	s.mu.Unlock()
	if conn != nil {
		_ = conn.client.Close()
	}
}

// SSHConnectionStatus reports whether a persistent connection is currently
// held and which server it's connected to (sshConnKey's host:port:username
// form) — the frontend uses this to restore "Bağlı" state after a reload.
func (s *BulkPortAuditService) SSHConnectionStatus() (connected bool, key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeSSH == nil {
		return false, ""
	}
	return true, s.activeSSH.key
}

// acquireSSHClient returns the persistent connection from ConnectSSH when
// it matches req's host/port/username, otherwise dials a fresh ad-hoc one
// exactly as before. owned reports which case happened: true means the
// caller dialed its own client and is responsible for closing it when
// done; false means the client is borrowed from the persistent connection
// and must be left open for other jobs to keep using.
func (s *BulkPortAuditService) acquireSSHClient(req BulkPortAuditRequest) (client *ssh.Client, owned bool, err error) {
	s.mu.Lock()
	if s.activeSSH != nil && s.activeSSH.key == sshConnKey(req) {
		client := s.activeSSH.client
		s.mu.Unlock()
		return client, false, nil
	}
	s.mu.Unlock()

	client, err = dialSSHClient(req)
	return client, true, err
}

// evictActiveSSHClient drops the persistent connection if it's the same
// client that just failed a request — the server may have rebooted or the
// network dropped underneath it. Guarded by identity (not just "is a
// persistent connection active") so a stale error from a job that grabbed
// the client just before a reconnect can't evict the new, healthy one.
func (s *BulkPortAuditService) evictActiveSSHClient(client *ssh.Client) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.activeSSH != nil && s.activeSSH.client == client {
		_ = s.activeSSH.client.Close()
		s.activeSSH = nil
	}
}

// buildRemoteAuditScript renders a self-contained bash script that mirrors
// runLocalAudit's approach exactly: one independent, paced loop per target
// IP, all running concurrently as background jobs. Every piece of
// caller-controlled text (IPs, device names) is base64-encoded before
// being embedded and only decoded inside the script right before use —
// this sidesteps shell-quoting/injection concerns entirely rather than
// trying to escape arbitrary device names correctly. Dial timeout (and the
// burst size derived from it) is per-target — domestic vs international,
// same as runLocalAudit — so each target's row in TARGETS_B64 carries its
// own timeout/max-inflight values rather than reading a single global one.
func buildRemoteAuditScript(targets []auditTarget, ports []int, portMode string, portsPerSecond float64, domesticTimeoutSeconds float64, intlTimeoutSeconds float64, maxConcurrentDials int, portRetries int) string {
	delaySeconds := 1 / portsPerSecond
	maxInFlightFor := func(timeoutSeconds float64) int {
		return int(math.Ceil(timeoutSeconds/delaySeconds)) + 4
	}

	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\nset -u\n")
	fmt.Fprintf(&b, "DELAY=%s\n", strconv.FormatFloat(delaySeconds, 'f', -1, 64))
	fmt.Fprintf(&b, "MAX_CONCURRENT_DIALS=%d\n", maxConcurrentDials)
	fmt.Fprintf(&b, "PORT_RETRIES=%d\n", portRetries)

	// A FIFO-backed counting semaphore (fd 9) — the classic bash pattern
	// for bounding concurrency across background jobs. It's set up once
	// here, before any `process_target &` is forked, so every target's
	// subshells (and every port probe within them) inherit the same fd
	// and are drawing from one shared, job-wide pool of tokens — this is
	// what makes MAX_CONCURRENT_DIALS a true global cap rather than a
	// per-target one (that's MAX_INFLIGHT's job, separately).
	b.WriteString(`
AUDIT_SEM_FIFO=$(mktemp -u)
mkfifo "$AUDIT_SEM_FIFO"
exec 9<>"$AUDIT_SEM_FIFO"
rm -f "$AUDIT_SEM_FIFO"
for _ in $(seq 1 "$MAX_CONCURRENT_DIALS"); do echo >&9; done
`)

	b.WriteString("read -r -d '' TARGETS_B64 <<'EOF_TARGETS' || true\n")
	for _, t := range targets {
		timeoutSeconds := intlTimeoutSeconds
		if t.isDomestic {
			timeoutSeconds = domesticTimeoutSeconds
		}
		maxInFlight := maxInFlightFor(timeoutSeconds)
		fmt.Fprintf(&b, "%s %s %s %d\n",
			base64.StdEncoding.EncodeToString([]byte(t.ip)),
			base64.StdEncoding.EncodeToString([]byte(t.deviceName)),
			strconv.FormatFloat(timeoutSeconds, 'f', -1, 64),
			maxInFlight)
	}
	b.WriteString("EOF_TARGETS\n")

	b.WriteString(`
declare -a IPS=()
declare -a DEVICES_B64=()
declare -a TIMEOUTS=()
declare -a MAX_INFLIGHTS=()
while read -r ipb64 devb64 timeout_sec max_inflight; do
  [ -z "${ipb64:-}" ] && continue
  IPS+=("$(printf '%s' "$ipb64" | base64 -d)")
  DEVICES_B64+=("$devb64")
  TIMEOUTS+=("$timeout_sec")
  MAX_INFLIGHTS+=("$max_inflight")
done <<< "$TARGETS_B64"
`)

	if portMode == "full" {
		b.WriteString("mapfile -t PORTS < <(seq 1 65535)\n")
	} else {
		portStrings := make([]string, len(ports))
		for i, p := range ports {
			portStrings[i] = strconv.Itoa(p)
		}
		fmt.Fprintf(&b, "PORTS=(%s)\n", strings.Join(portStrings, " "))
	}

	// process_target loops through every port for exactly one IP, firing
	// each probe as a background subshell and sleeping the fixed "$DELAY"
	// every iteration regardless of how long that probe takes — the next
	// port is always on schedule, mirroring runLocalAudit's async model.
	// Its own timeout/max-inflight (3rd/4th args, domestic vs
	// international — see TARGETS_B64 above) bound how many of this
	// target's own probes can be outstanding at once (sized so a probe
	// taking the full timeout never waits for a slot — a safety valve,
	// not a normal-case throttle), enforced with `wait -n` (bash >=4.3).
	// Progress is reported at most once a second per target (mirroring the
	// local-audit path's 1-second ticker) rather than after a fixed
	// fraction of the port list — a count-based "every N ports" cadence
	// looks fine for a quick scan but effectively never fires for a large
	// port range at a low, rate-limited pace (e.g. "every 3276 ports" on a
	// full 1-65535 scan can be many minutes between updates), which is
	// exactly what showed up as "stuck at 0" during a slow international
	// full-range scan.
	//
	// Each probe subshell takes one token from the global fd-9 semaphore
	// per attempt (not for its whole retry sequence), retrying up to
	// PORT_RETRIES times only when the result is ambiguous. /dev/tcp
	// doesn't distinguish "connection refused" from "timed out" by exit
	// code, so elapsed time is used as a stand-in for Go's
	// isConnectionRefused check: a fast failure is treated as a
	// definitive "closed" (no retry), one that ran close to the full
	// timeout is treated as "filtered" (retry-eligible).
	b.WriteString(`
PORTS_TOTAL=${#PORTS[@]}

process_target() {
  local ip="$1" devb64="$2" timeout_sec="$3" max_inflight="$4"
  local dev
  dev=$(printf '%s' "$devb64" | base64 -d)
  dev=${dev//\"/\\\"}
  local filtered_threshold_ns
  filtered_threshold_ns=$(awk "BEGIN{printf \"%d\", $timeout_sec*1000000000*0.9}")
  local i=0 inflight=0 now_ts
  local next_progress_ts=$(( $(date +%s) + 1 ))
  for p in "${PORTS[@]}"; do
    (
      attempt=0
      result="filtered"
      while [ "$attempt" -le "$PORT_RETRIES" ]; do
        read -u 9
        start_ns=$(date +%s%N)
        if timeout "$timeout_sec" bash -c 'echo > /dev/tcp/"$0"/"$1"' "$ip" "$p" 2>/dev/null; then
          echo >&9
          result="open"
          break
        fi
        elapsed_ns=$(( $(date +%s%N) - start_ns ))
        echo >&9
        if [ "$elapsed_ns" -lt "$filtered_threshold_ns" ]; then
          result="closed"
          break
        fi
        attempt=$((attempt + 1))
      done
      if [ "$result" = "open" ]; then
        printf '{"type":"port_open","ip":"%s","port":%s,"device":"%s"}\n' "$ip" "$p" "$dev"
      fi
    ) &
    inflight=$((inflight + 1))
    if [ "$inflight" -ge "$max_inflight" ]; then
      wait -n
      inflight=$((inflight - 1))
    fi
    i=$((i + 1))
    now_ts=$(date +%s)
    if [ "$i" -eq "$PORTS_TOTAL" ] || [ "$now_ts" -ge "$next_progress_ts" ]; then
      printf '{"type":"progress","ip":"%s","portsDone":%d,"portsTotal":%d}\n' "$ip" "$i" "$PORTS_TOTAL"
      next_progress_ts=$((now_ts + 1))
    fi
    if [ "$i" -lt "$PORTS_TOTAL" ]; then
      sleep "$DELAY"
    fi
  done
  wait
}
export -f process_target

for i in "${!IPS[@]}"; do
  process_target "${IPS[$i]}" "${DEVICES_B64[$i]}" "${TIMEOUTS[$i]}" "${MAX_INFLIGHTS[$i]}" &
done
wait
`)

	return b.String()
}
