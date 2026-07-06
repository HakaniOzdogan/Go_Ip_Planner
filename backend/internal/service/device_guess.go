package service

import "strings"

// deviceVendorHints maps a substring of the vendor name to a device-type
// guess — checked before hostname/port hints since a known vendor is the
// most reliable of the three signals.
var deviceVendorHints = []struct {
	substr string
	guess  string
}{
	{"raspberry pi", "Raspberry Pi"},
	{"tp-link", "Router/AP"},
	{"netgear", "Router/AP"},
	{"ubiquiti", "Router/AP"},
	{"asustek", "Router/AP"},
	{"d-link", "Router/AP"},
	{"philips hue", "Smart Bulb"},
	{"sonos", "Speaker"},
	{"apple", "Apple Device"},
	{"vmware", "Virtual Machine"},
	{"virtualbox", "Virtual Machine"},
	{"parallels", "Virtual Machine"},
	{"espressif", "IoT Device"},
}

var deviceHostnameHints = []struct {
	substr string
	guess  string
}{
	{"iphone", "iOS Device"},
	{"ipad", "iOS Device"},
	{"android", "Android Device"},
	{"printer", "Printer"},
	{"dvr", "Camera/DVR"},
	{"nvr", "Camera/DVR"},
	{"camera", "Camera/DVR"},
	{"router", "Router/AP"},
	{"gateway", "Router/AP"},
}

// guessDeviceType returns a best-effort device category from whichever
// signals are available, in order of reliability: vendor, then hostname,
// then open ports. It returns "" (shown as "—" in the UI) when nothing
// matches rather than forcing a guess — this is a heuristic, not a fact.
func guessDeviceType(hostname, vendor string, ports []PortCheckResult) string {
	lowerVendor := strings.ToLower(vendor)
	for _, hint := range deviceVendorHints {
		if strings.Contains(lowerVendor, hint.substr) {
			return hint.guess
		}
	}

	lowerHostname := strings.ToLower(hostname)
	for _, hint := range deviceHostnameHints {
		if strings.Contains(lowerHostname, hint.substr) {
			return hint.guess
		}
	}

	return guessDeviceTypeFromPorts(ports)
}

func guessDeviceTypeFromPorts(ports []PortCheckResult) string {
	open := map[int]bool{}
	for _, p := range ports {
		if p.Status == "open" {
			open[p.Port] = true
		}
	}
	if len(open) == 0 {
		return ""
	}

	hasPortInRange := func(low, high int) bool {
		for port := range open {
			if port >= low && port <= high {
				return true
			}
		}
		return false
	}

	switch {
	case open[9100] || open[631]:
		return "Printer"
	case open[554] || hasPortInRange(8000, 8100):
		return "Camera/DVR"
	case open[3389]:
		return "Windows PC"
	case open[62078]:
		return "iOS Device"
	case open[5000] || open[7000]:
		return "Apple Device"
	case open[22] && !open[3389]:
		return "Linux Server"
	case open[53] || open[67]:
		return "Router/AP"
	default:
		return ""
	}
}
