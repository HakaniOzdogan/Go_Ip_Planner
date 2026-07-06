//go:build windows

package service

import (
	"os/exec"
	"regexp"
	"strings"
)

// Windows "arp -a" prints one section per interface, then rows like:
//   192.168.30.105       ac-2b-6e-c4-4b-77     dynamic
var windowsArpRow = regexp.MustCompile(`^\s*(\d+\.\d+\.\d+\.\d+)\s+([0-9a-fA-F]{2}(?:-[0-9a-fA-F]{2}){5})\s+\w+`)

// loadARPTable shells out to the OS's arp command once per scan and returns
// every IP -> MAC mapping it currently knows about. This only ever reflects
// entries for hosts on the same local network segment as this machine — ARP
// is a Layer 2 protocol, so a remote/different-subnet host's MAC is never
// visible here no matter how the scan is run. Any failure (arp missing,
// permission denied, unexpected output) yields an empty map rather than an
// error, since MAC/vendor is a nice-to-have, not required for a scan to work.
func loadARPTable() map[string]string {
	table := map[string]string{}

	out, err := exec.Command("arp", "-a").Output()
	if err != nil {
		return table
	}

	for _, line := range strings.Split(string(out), "\n") {
		m := windowsArpRow.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		table[m[1]] = normalizeMAC(m[2])
	}

	return table
}
