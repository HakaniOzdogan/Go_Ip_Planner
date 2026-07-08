//go:build !windows

package service

import (
	"errors"
	"os/exec"
	"regexp"
	"strings"
)

// Unix "ip route show default" prints one line per default route, e.g.:
//
//	default via 192.168.1.1 dev eth0 proto dhcp metric 100
//
// This doesn't disambiguate between multiple default routes across
// interfaces the way the Windows implementation does (matching by local
// IP) — good enough for the common single-NIC case this tool targets.
var unixDefaultRouteLine = regexp.MustCompile(`^default via (\d+\.\d+\.\d+\.\d+)`)

// defaultGatewayFor is the Unix counterpart to the Windows implementation in
// gateway_lookup_windows.go — see that file for the shared rationale.
func defaultGatewayFor(localIP string) (string, error) {
	out, err := exec.Command("ip", "route", "show", "default").Output()
	if err != nil {
		return "", err
	}

	for _, line := range strings.Split(string(out), "\n") {
		m := unixDefaultRouteLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		return m[1], nil
	}

	return "", errors.New("no default route found")
}
