package service

import (
	"context"
	"fmt"
)

type FirewallRuleRequest struct {
	Port int `json:"port"`
}

// FirewallRuleStatus reports the outcome of a firewall operation. Success
// (rather than a Go error) is how a failed netsh invocation is reported —
// wrong privileges, a rule that already exists, whatever it may be — the
// command genuinely ran, it just didn't succeed, and Detail carries its
// raw output back so the caller can read exactly why themselves instead
// of trusting a guess at classifying localized Windows error text.
type FirewallRuleStatus struct {
	Port     int    `json:"port"`
	RuleName string `json:"ruleName"`
	Open     bool   `json:"open"`
	Success  bool   `json:"success"`
	Detail   string `json:"detail,omitempty"`
}

type FirewallService struct{}

func NewFirewallService() *FirewallService {
	return &FirewallService{}
}

// firewallRuleName is deterministic and namespaced so this app only ever
// touches rules it created itself — never anything already on the system.
func firewallRuleName(port int) string {
	return fmt.Sprintf("GoIPCalculator-Port-%d", port)
}

func (s *FirewallService) Open(ctx context.Context, req FirewallRuleRequest) (FirewallRuleStatus, error) {
	port, err := validatePort(req.Port)
	if err != nil {
		return FirewallRuleStatus{}, err
	}
	ruleName := firewallRuleName(port)
	detail, ok, err := addFirewallRule(ctx, port, ruleName)
	if err != nil {
		return FirewallRuleStatus{Port: port, RuleName: ruleName, Detail: detail}, err
	}
	return FirewallRuleStatus{Port: port, RuleName: ruleName, Open: ok, Success: ok, Detail: detail}, nil
}

func (s *FirewallService) Close(ctx context.Context, req FirewallRuleRequest) (FirewallRuleStatus, error) {
	port, err := validatePort(req.Port)
	if err != nil {
		return FirewallRuleStatus{}, err
	}
	ruleName := firewallRuleName(port)
	detail, ok, err := removeFirewallRule(ctx, port, ruleName)
	if err != nil {
		return FirewallRuleStatus{Port: port, RuleName: ruleName, Detail: detail}, err
	}
	return FirewallRuleStatus{Port: port, RuleName: ruleName, Open: false, Success: ok, Detail: detail}, nil
}

func (s *FirewallService) Status(ctx context.Context, req FirewallRuleRequest) (FirewallRuleStatus, error) {
	port, err := validatePort(req.Port)
	if err != nil {
		return FirewallRuleStatus{}, err
	}
	ruleName := firewallRuleName(port)
	open, detail, err := firewallRuleExists(ctx, port, ruleName)
	if err != nil {
		return FirewallRuleStatus{Port: port, RuleName: ruleName, Detail: detail}, err
	}
	return FirewallRuleStatus{Port: port, RuleName: ruleName, Open: open, Success: true, Detail: detail}, nil
}
