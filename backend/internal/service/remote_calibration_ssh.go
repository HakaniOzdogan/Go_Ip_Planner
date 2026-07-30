package service

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"go-ip-calculator/backend/internal/domain/subnet"
)

// calibrationProbeScript is a small, persistent bash loop: it reads one
// "ip port timeoutMs" request per line from stdin and writes back one
// "status elapsedNs" response per line. Running as the SSH command directly
// (not written into the session's stdin the way runRemoteSSHAuditCore's
// scan script is) keeps stdin free for this live request/response
// protocol, instead of being consumed as the program's own source text.
//
// Driving the probe this way — rather than reimplementing the RTT/ramp
// math in bash — lets calibrateTarget's existing, already-correct Go logic
// run completely unchanged for a remote target; only the single "dial this
// port" primitive moves to the far end of the SSH connection. elapsed_ns is
// measured with the remote box's own clock, around only the dial itself, so
// it never includes SSH round-trip time — that would otherwise inflate
// every RTT/degradation reading by the channel's own latency and defeat
// the point of measuring from the real vantage point.
const calibrationProbeScript = `while IFS=' ' read -r ip port timeout_ms; do
  [ -z "$ip" ] && continue
  timeout_sec=$(awk "BEGIN{printf \"%.3f\", $timeout_ms/1000}")
  threshold_ns=$(awk "BEGIN{printf \"%d\", $timeout_ms*1000000*0.9}")
  start_ns=$(date +%s%N)
  if timeout "$timeout_sec" bash -c 'echo > /dev/tcp/"$0"/"$1"' "$ip" "$port" 2>/dev/null; then
    status="open"
  else
    elapsed_ns=$(( $(date +%s%N) - start_ns ))
    if [ "$elapsed_ns" -lt "$threshold_ns" ]; then status="closed"; else status="filtered"; fi
  fi
  elapsed_ns=$(( $(date +%s%N) - start_ns ))
  printf '%s %d\n' "$status" "$elapsed_ns"
done
`

// shellSingleQuote wraps s so a POSIX shell treats it as one literal
// argument, escaping any single quotes it contains (' -> '\''). Used to
// pass the fixed calibrationProbeScript as a "bash -c" argument — keeping
// it off stdin, unlike the scan script — without needing to worry about
// its own embedded quoting.
func shellSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// remoteCalibrationProber drives one calibrationProbeScript session.
// Requests and responses are strictly one-in-one-out (the script never
// gets ahead of its input), so probe() is only safe to call from one
// goroutine at a time — enforced with its own mutex — but that's never a
// real constraint here since RunCalibration gives each target its own
// prober/session rather than sharing one.
type remoteCalibrationProber struct {
	session *ssh.Session
	stdin   io.WriteCloser
	stdout  *bufio.Scanner
	mu      sync.Mutex
}

func newRemoteCalibrationProber(client *ssh.Client) (*remoteCalibrationProber, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}

	stdin, err := session.StdinPipe()
	if err != nil {
		session.Close()
		return nil, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		session.Close()
		return nil, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}

	if err := session.Start("bash -c " + shellSingleQuote(calibrationProbeScript)); err != nil {
		session.Close()
		return nil, subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 4096), 64*1024)

	return &remoteCalibrationProber{session: session, stdin: stdin, stdout: scanner}, nil
}

// probe matches calibrationProbeFunc's shape: send one request line, block
// for its matching response line. A malformed or missing response (session
// died mid-flight, context cancelled) is reported as "filtered" — the same
// "no definitive answer" meaning calibrateTarget already gives a dial that
// timed out, so the ramp math doesn't need a separate error path for it.
func (p *remoteCalibrationProber) probe(_ context.Context, timeout time.Duration, ip string, port int) (string, time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if _, err := fmt.Fprintf(p.stdin, "%s %d %d\n", ip, port, timeout.Milliseconds()); err != nil {
		return "filtered", 0
	}
	if !p.stdout.Scan() {
		return "filtered", 0
	}
	fields := strings.Fields(p.stdout.Text())
	if len(fields) != 2 {
		return "filtered", 0
	}
	elapsedNs, err := strconv.ParseInt(fields[1], 10, 64)
	if err != nil {
		return "filtered", 0
	}
	return fields[0], time.Duration(elapsedNs)
}

func (p *remoteCalibrationProber) close() {
	_ = p.stdin.Close()
	_ = p.session.Close()
}
