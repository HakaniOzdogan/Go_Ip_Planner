//go:build !windows

package service

import (
	"context"
	"os/exec"
	"time"
)

// pingHost is the Unix counterpart to ping_windows.go — see that file for
// the shared rationale (shell out instead of a raw socket, exit code only).
// The timeout is enforced via the command's context rather than a "-W" flag,
// since that flag's unit differs between Linux (seconds) and macOS/BSD
// (milliseconds).
func pingHost(ctx context.Context, host string) bool {
	ctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
	defer cancel()

	err := exec.CommandContext(ctx, "ping", "-c", "1", host).Run()
	return err == nil
}
