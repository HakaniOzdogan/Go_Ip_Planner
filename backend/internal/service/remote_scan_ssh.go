package service

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"

	"context"

	"go-ip-calculator/backend/internal/domain/subnet"
)

const (
	sshDialTimeout         = 10 * time.Second
	remoteAuditConcurrency = 100 // "xargs -P" on the remote box; kept lower than the local engine's since the remote server's own resources are unknown
)

// remoteScriptLine is one JSON line the generated bash script prints to its
// own stdout — the exact same "port_open"/"progress" shape runLocalAudit's
// events carry, so both origins feed the same translation into
// BulkAuditEvent further down.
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
// script's stdout is read line-by-line as it runs and translated into the
// same BulkAuditEvent shape runLocalAudit emits, so the frontend can't
// tell (and doesn't need to know) which origin actually produced them.
func (s *BulkPortAuditService) runRemoteSSHAudit(ctx context.Context, req BulkPortAuditRequest, targets []auditTarget, ports []int, events chan<- BulkAuditEvent) error {
	config, err := buildSSHClientConfig(req)
	if err != nil {
		return err
	}

	port := req.SSHPort
	if port == 0 {
		port = 22
	}
	addr := fmt.Sprintf("%s:%d", req.SSHHost, port)

	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	defer client.Close()

	session, err := client.NewSession()
	if err != nil {
		return subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	defer session.Close()

	stdin, err := session.StdinPipe()
	if err != nil {
		return subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}
	stdout, err := session.StdoutPipe()
	if err != nil {
		return subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}

	if err := session.Start("bash"); err != nil {
		return subnet.CodeError{Code: "SSH_CONNECT_FAILED", Err: err}
	}

	script := buildRemoteAuditScript(targets, ports, req.PortMode, req.BatchSize, remoteAuditConcurrency)
	go func() {
		_, _ = stdin.Write([]byte(script))
		_ = stdin.Close()
	}()

	// A cancelled context (client closed the stream) signals the remote
	// script to stop the same way Ctrl-C would, rather than leaving it
	// running on the remote box after we've stopped listening.
	stopped := false
	go func() {
		<-ctx.Done()
		stopped = true
		_ = session.Signal(ssh.SIGINT)
		_ = session.Close()
	}()

	openPorts := make(map[string][]int)
	var mu sync.Mutex

	scanner := bufio.NewScanner(stdout)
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
			events <- BulkAuditEvent{Type: "progress", PortsDone: parsed.PortsDone, PortsTotal: parsed.PortsTotal}
		}
	}

	_ = session.Wait() // exit status is uninteresting here — SIGINT on cancel legitimately makes this non-zero

	if stopped {
		events <- BulkAuditEvent{Type: "stopped"}
		return nil
	}
	events <- BulkAuditEvent{Type: "done", Result: buildAuditResult(targets, openPorts, len(ports))}
	return nil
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

// buildRemoteAuditScript renders a self-contained bash script. Every piece
// of caller-controlled text (IPs, device names) is base64-encoded before
// being embedded and only decoded inside the script right before use —
// this sidesteps shell-quoting/injection concerns entirely rather than
// trying to escape arbitrary device names correctly.
func buildRemoteAuditScript(targets []auditTarget, ports []int, portMode string, batchSize int, concurrency int) string {
	var b strings.Builder
	b.WriteString("#!/usr/bin/env bash\nset -u\n")
	fmt.Fprintf(&b, "BATCH_SIZE=%d\nCONCURRENCY=%d\n", batchSize, concurrency)

	b.WriteString("read -r -d '' TARGETS_B64 <<'EOF_TARGETS' || true\n")
	for _, t := range targets {
		fmt.Fprintf(&b, "%s %s\n", base64.StdEncoding.EncodeToString([]byte(t.ip)), base64.StdEncoding.EncodeToString([]byte(t.deviceName)))
	}
	b.WriteString("EOF_TARGETS\n")

	b.WriteString(`
declare -a IPS=()
declare -a DEVICES_B64=()
while read -r ipb64 devb64; do
  [ -z "${ipb64:-}" ] && continue
  IPS+=("$(printf '%s' "$ipb64" | base64 -d)")
  DEVICES_B64+=("$devb64")
done <<< "$TARGETS_B64"

check_one() {
  local ip="$1" port="$2" devb64="$3"
  if timeout 2 bash -c 'echo > /dev/tcp/"$0"/"$1"' "$ip" "$port" 2>/dev/null; then
    local dev
    dev=$(printf '%s' "$devb64" | base64 -d)
    dev=${dev//\"/\\\"}
    printf '{"type":"port_open","ip":"%s","port":%s,"device":"%s"}\n' "$ip" "$port" "$dev"
  fi
}
export -f check_one

run_batch() {
  local -a batch_ports=("$@")
  {
    for p in "${batch_ports[@]}"; do
      for i in "${!IPS[@]}"; do
        printf '%s %s %s\n' "${IPS[$i]}" "$p" "${DEVICES_B64[$i]}"
      done
    done
  } | xargs -P "$CONCURRENCY" -n 3 bash -c 'check_one "$0" "$1" "$2"'
}
`)

	if portMode == "full" {
		b.WriteString(`
PORTS_TOTAL=65535
port=1
while [ $port -le $PORTS_TOTAL ]; do
  end=$((port + BATCH_SIZE - 1))
  [ $end -gt $PORTS_TOTAL ] && end=$PORTS_TOTAL
  run_batch $(seq $port $end)
  printf '{"type":"progress","portsDone":%d,"portsTotal":%d}\n' "$end" "$PORTS_TOTAL"
  port=$((end + 1))
done
`)
	} else {
		portStrings := make([]string, len(ports))
		for i, p := range ports {
			portStrings[i] = strconv.Itoa(p)
		}
		fmt.Fprintf(&b, "\nPORTS=(%s)\nPORTS_TOTAL=${#PORTS[@]}\nidx=0\nwhile [ $idx -lt $PORTS_TOTAL ]; do\n", strings.Join(portStrings, " "))
		b.WriteString(`  batch=("${PORTS[@]:$idx:$BATCH_SIZE}")
  run_batch "${batch[@]}"
  idx=$((idx + BATCH_SIZE))
  done_count=$idx
  [ $done_count -gt $PORTS_TOTAL ] && done_count=$PORTS_TOTAL
  printf '{"type":"progress","portsDone":%d,"portsTotal":%d}\n' "$done_count" "$PORTS_TOTAL"
done
`)
	}

	return b.String()
}
