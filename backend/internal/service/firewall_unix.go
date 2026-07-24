//go:build !windows

package service

import (
	"context"
	"errors"

	"go-ip-calculator/backend/internal/domain/subnet"
)

// This app manages Windows Firewall rules specifically (netsh advfirewall);
// there's no equivalent implementation for other platforms here, so these
// stubs exist only so the rest of the package still builds everywhere.
func addFirewallRule(_ context.Context, _ int, _ string) (string, bool, error) {
	return "", false, subnet.CodeError{Code: "FIREWALL_UNSUPPORTED", Err: errors.New("firewall rule management is only implemented for Windows")}
}

func removeFirewallRule(_ context.Context, _ int, _ string) (string, bool, error) {
	return "", false, subnet.CodeError{Code: "FIREWALL_UNSUPPORTED", Err: errors.New("firewall rule management is only implemented for Windows")}
}

func firewallRuleExists(_ context.Context, _ int, _ string) (bool, string, error) {
	return false, "", subnet.CodeError{Code: "FIREWALL_UNSUPPORTED", Err: errors.New("firewall rule management is only implemented for Windows")}
}
