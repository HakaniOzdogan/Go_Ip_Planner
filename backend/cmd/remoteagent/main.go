// remoteagent is a small, standalone binary deployed onto a remote SSH
// scan server (see backend/internal/service/remote_scan_ssh.go) to replace
// the hand-written bash port-scanning script: bash has to fork+exec a new
// OS process for every single port dial, which becomes real, measurable
// overhead at the port counts a "Full Ports (1-65535)" audit scans. This
// binary does the exact same job with goroutines instead — no process
// creation per port — while speaking the identical newline-delimited JSON
// protocol the bash script already used, so the Go side that drives it
// (runRemoteSSHAuditCore) barely has to change.
//
// Protocol: one JSON job object read from stdin (see jobSpec), then one
// JSON event object written to stdout per line (see event) as the scan
// progresses, ending once every target has finished every port.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type jobTarget struct {
	IP          string `json:"ip"`
	Device      string `json:"device"`
	TimeoutMs   int    `json:"timeoutMs"`
	MaxInflight int    `json:"maxInflight"`
}

type jobSpec struct {
	Targets     []jobTarget `json:"targets"`
	Ports       []int       `json:"ports"`
	RatePerSec  float64     `json:"ratePerSec"`
	PortRetries int         `json:"portRetries"`
	// MaxConcurrentDials bounds how many dials may be outstanding across
	// the WHOLE job at once (every target combined) — a real ceiling
	// against running out of file descriptors on a job with many targets,
	// on top of each target's own MaxInflight burst limit.
	MaxConcurrentDials int `json:"maxConcurrentDials"`
}

type event struct {
	Type       string `json:"type"`
	IP         string `json:"ip,omitempty"`
	Port       int    `json:"port,omitempty"`
	Device     string `json:"device,omitempty"`
	PortsDone  int    `json:"portsDone,omitempty"`
	PortsTotal int    `json:"portsTotal,omitempty"`
	Message    string `json:"message,omitempty"`
}

const progressInterval = 1 * time.Second

func main() {
	var job jobSpec
	if err := json.NewDecoder(bufio.NewReader(os.Stdin)).Decode(&job); err != nil {
		emitLocked(&sync.Mutex{}, bufio.NewWriter(os.Stdout), event{Type: "error", Message: err.Error()})
		os.Exit(1)
	}

	out := bufio.NewWriter(os.Stdout)
	defer out.Flush()
	var outMu sync.Mutex

	rate := job.RatePerSec
	if rate <= 0 {
		rate = 5
	}
	interval := time.Duration(float64(time.Second) / rate)
	portsTotal := len(job.Ports)

	maxConcurrentDials := job.MaxConcurrentDials
	if maxConcurrentDials <= 0 {
		maxConcurrentDials = 512
	}
	globalSem := make(chan struct{}, maxConcurrentDials)

	var wg sync.WaitGroup
	for _, t := range job.Targets {
		wg.Add(1)
		go func(t jobTarget) {
			defer wg.Done()
			scanTarget(t, job.Ports, interval, job.PortRetries, portsTotal, globalSem, &outMu, out)
		}(t)
	}
	wg.Wait()

	emitLocked(&outMu, out, event{Type: "done"})
}

func scanTarget(t jobTarget, ports []int, interval time.Duration, portRetries int, portsTotal int, globalSem chan struct{}, outMu *sync.Mutex, out *bufio.Writer) {
	timeout := time.Duration(t.TimeoutMs) * time.Millisecond
	if timeout <= 0 {
		timeout = 800 * time.Millisecond
	}
	maxInflight := t.MaxInflight
	if maxInflight <= 0 {
		maxInflight = 8
	}
	sem := make(chan struct{}, maxInflight)

	var done int64
	progressDone := make(chan struct{})
	go func() {
		ticker := time.NewTicker(progressInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				emitLocked(outMu, out, event{Type: "progress", IP: t.IP, PortsDone: int(atomic.LoadInt64(&done)), PortsTotal: portsTotal})
			case <-progressDone:
				return
			}
		}
	}()

	var probesWG sync.WaitGroup
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for i, port := range ports {
		sem <- struct{}{}
		probesWG.Add(1)
		go func(port int) {
			defer probesWG.Done()
			defer func() { <-sem }()

			status := "filtered"
			for attempt := 0; attempt <= portRetries; attempt++ {
				globalSem <- struct{}{}
				status = dialPort(timeout, t.IP, port)
				<-globalSem
				if status != "filtered" {
					break
				}
			}
			if status == "open" {
				emitLocked(outMu, out, event{Type: "port_open", IP: t.IP, Port: port, Device: t.Device})
			}
			atomic.AddInt64(&done, 1)
		}(port)

		if i < len(ports)-1 {
			<-ticker.C
		}
	}
	probesWG.Wait()
	close(progressDone)
	emitLocked(outMu, out, event{Type: "progress", IP: t.IP, PortsDone: portsTotal, PortsTotal: portsTotal})
}

// dialPort mirrors the backend's own dialPort (portcheck_service.go):
// "connection refused" is a definitive closed port; anything else that
// fails (including a timeout) is ambiguous ("filtered") — a firewall
// silently dropping the packet looks identical to a slow-but-open port
// from here, so it isn't reported as closed.
func dialPort(timeout time.Duration, host string, port int) string {
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), timeout)
	if err != nil {
		if strings.Contains(err.Error(), "refused") {
			return "closed"
		}
		return "filtered"
	}
	_ = conn.Close()
	return "open"
}

func emitLocked(mu *sync.Mutex, out *bufio.Writer, e event) {
	mu.Lock()
	defer mu.Unlock()
	b, err := json.Marshal(e)
	if err != nil {
		return
	}
	out.Write(b)
	out.WriteByte('\n')
	out.Flush()
	if e.Type == "error" {
		fmt.Fprintln(os.Stderr, string(b))
	}
}
