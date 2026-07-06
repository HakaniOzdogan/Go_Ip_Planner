//go:build windows

package service

import (
	"context"
	"os/exec"
	"time"
)

// pingHost shells out to the OS ping command rather than opening a raw ICMP
// socket, since raw sockets need administrator privileges on Windows — this
// works from an ordinary process. A single echo request with a short
// timeout is enough to tell live-but-firewalled hosts apart from actually
// down ones; the exit code alone (0 = got a reply) is all that's read, so
// locale/language differences in ping's text output don't matter.
func pingHost(ctx context.Context, host string) bool {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	err := exec.CommandContext(ctx, "ping", "-n", "1", "-w", "300", host).Run()
	return err == nil
}
