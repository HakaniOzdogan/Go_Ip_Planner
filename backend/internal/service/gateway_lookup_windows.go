//go:build windows

package service

import (
	"errors"
	"os/exec"
	"regexp"
	"strings"
)

// Windows "route print -4" prints a fixed-width IPv4 route table; the
// default-route row always has 0.0.0.0 as both destination and netmask,
// followed by the gateway IP and then the local interface IP that owns the
// route, e.g.:
//
//	Network Destination        Netmask          Gateway       Interface  Metric
//	          0.0.0.0          0.0.0.0    192.168.30.1    192.168.30.104     25
//
// The column headers above are localized on non-English Windows, but the
// data rows are pure numbers, so matching on those (like windowsArpRow does
// for "arp -a") stays locale-independent.
var windowsDefaultRouteRow = regexp.MustCompile(`^\s*0\.0\.0\.0\s+0\.0\.0\.0\s+(\d+\.\d+\.\d+\.\d+)\s+(\d+\.\d+\.\d+\.\d+)\s+\d+`)

// defaultGatewayFor shells out to "route print" and returns the gateway IP
// of the default route owned by the interface whose local address is
// localIP. If more than one default route exists (e.g. a VPN adapter
// alongside the physical NIC), matching by localIP picks the right one
// instead of an arbitrary first match.
func defaultGatewayFor(localIP string) (string, error) {
	out, err := exec.Command("route", "print", "-4").Output()
	if err != nil {
		return "", err
	}

	var fallback string
	for _, line := range strings.Split(string(out), "\n") {
		m := windowsDefaultRouteRow.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		gateway, iface := m[1], m[2]
		if iface == localIP {
			return gateway, nil
		}
		if fallback == "" {
			fallback = gateway
		}
	}

	if fallback != "" {
		return fallback, nil
	}
	return "", errors.New("no default route found")
}
