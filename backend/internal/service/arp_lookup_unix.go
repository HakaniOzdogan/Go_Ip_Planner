//go:build !windows

package service

import (
	"os/exec"
	"regexp"
	"strings"
)

// Unix "arp -a" prints rows like:
//   ? (192.168.1.1) at aa:bb:cc:dd:ee:ff [ether] on eth0        (Linux)
//   ? (192.168.1.1) at 0:50:56:c0:0:8 on en0 ifscope [ethernet] (macOS, octets may be un-padded)
var unixArpRow = regexp.MustCompile(`\(([\d.]+)\)\s+at\s+([0-9a-fA-F:]+)`)

// loadARPTable is the Unix counterpart to the Windows implementation in
// arp_lookup_windows.go — see that file for the shared rationale (local
// segment only, best-effort, never fails the scan).
func loadARPTable() map[string]string {
	table := map[string]string{}

	out, err := exec.Command("arp", "-a").Output()
	if err != nil {
		return table
	}

	for _, line := range strings.Split(string(out), "\n") {
		m := unixArpRow.FindStringSubmatch(line)
		if m == nil || strings.EqualFold(m[2], "incomplete") {
			continue
		}
		table[m[1]] = normalizeMAC(m[2])
	}

	return table
}
