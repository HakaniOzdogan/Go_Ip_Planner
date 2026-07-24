//go:build windows

package service

import (
	"context"
	"errors"
	"os/exec"
	"strconv"
	"strings"

	"go-ip-calculator/backend/internal/domain/subnet"
)

// addFirewallRule shells out to netsh rather than any Windows firewall API
// package — same reasoning as pingHost/defaultGatewayFor in this file's
// siblings: an ordinary (non-elevated) process can still invoke netsh, it's
// just that the *command itself* will be denied by Windows if the process
// isn't running as Administrator. That denial (an *exec.ExitError — netsh
// ran and said no) is reported back as ok=false with the raw output text,
// not as a Go error — the caller reads the (possibly localized) message
// themselves rather than trusting a guess at classifying it. Only a
// failure to even launch netsh (binary missing, can't spawn a process at
// all) is a real error.
func addFirewallRule(ctx context.Context, port int, ruleName string) (text string, ok bool, err error) {
	out, runErr := exec.CommandContext(ctx, "netsh", "advfirewall", "firewall", "add", "rule",
		"name="+ruleName, "dir=in", "action=allow", "protocol=TCP", "localport="+strconv.Itoa(port),
	).CombinedOutput()
	return commandResult(out, runErr)
}

func removeFirewallRule(ctx context.Context, _ int, ruleName string) (text string, ok bool, err error) {
	out, runErr := exec.CommandContext(ctx, "netsh", "advfirewall", "firewall", "delete", "rule",
		"name="+ruleName,
	).CombinedOutput()
	return commandResult(out, runErr)
}

// commandResult distinguishes "netsh ran and refused" (*exec.ExitError —
// ok=false, text carries whatever netsh printed) from "netsh could not
// even be started" (a real Go error — the binary is missing, or the
// process couldn't be spawned at all).
func commandResult(out []byte, runErr error) (string, bool, error) {
	text := strings.TrimSpace(string(out))
	if runErr == nil {
		return text, true, nil
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) {
		return text, false, nil
	}
	return text, false, subnet.CodeError{Code: "FIREWALL_COMMAND_FAILED", Err: runErr}
}

// firewallRuleExists treats netsh's "no matching rule" exit as a normal
// closed result rather than an error — a rule simply not existing isn't a
// command failure, it's the answer to the question being asked.
func firewallRuleExists(ctx context.Context, _ int, ruleName string) (bool, string, error) {
	out, err := exec.CommandContext(ctx, "netsh", "advfirewall", "firewall", "show", "rule",
		"name="+ruleName,
	).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return false, text, nil
		}
		return false, text, subnet.CodeError{Code: "FIREWALL_COMMAND_FAILED", Err: err}
	}
	return true, text, nil
}
