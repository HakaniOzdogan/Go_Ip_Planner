package subnet

import (
	"strconv"
	"strings"
)

// MaxScanHosts caps the combined number of addresses across every
// comma-separated target so a network scan stays bounded and finishes in a
// reasonable time, no matter how many ranges are chained together.
const MaxScanHosts = 8192

// TargetGroup is the host list expanded from a single comma-separated
// segment of a target spec. Segments are kept separate (instead of being
// flattened into one big slice) so a caller can scan one range fully before
// moving to the next, rather than mixing hosts from every range into one
// pool at once.
type TargetGroup struct {
	Label string
	Hosts []string
}

type targetRange struct {
	start uint32
	end   uint32 // inclusive
}

// ExpandTargets parses a comma-separated target spec into ordered host
// groups, in the same style as Advanced IP Scanner's target field. Each
// segment may be:
//   - a CIDR block, e.g. "192.168.1.0/24"
//   - a full range, e.g. "172.19.128.1-172.19.143.254"
//   - a last-octet shorthand range, e.g. "192.168.1.1-254"
//   - a single address, e.g. "192.168.1.5"
func ExpandTargets(value string) ([]TargetGroup, error) {
	segments := splitSegments(value)
	if len(segments) == 0 {
		return nil, code("INVALID_TARGET", ErrInvalidTarget)
	}

	// Ranges are validated and counted before any host string is built, so
	// a single absurdly large segment (e.g. a stray "/8") is rejected
	// cheaply instead of allocating millions of strings first.
	ranges := make([]targetRange, len(segments))
	var total uint64
	for i, segment := range segments {
		r, err := parseTargetSegment(segment)
		if err != nil {
			return nil, err
		}
		ranges[i] = r
		total += uint64(r.end-r.start) + 1
	}
	if total > MaxScanHosts {
		return nil, code("NETWORK_TOO_LARGE", ErrNetworkTooLarge)
	}

	groups := make([]TargetGroup, len(segments))
	for i, r := range ranges {
		count := uint64(r.end-r.start) + 1
		hosts := make([]string, 0, count)
		ip := r.start
		for n := uint64(0); n < count; n++ {
			hosts = append(hosts, ipv4ToString(ip))
			ip++
		}
		groups[i] = TargetGroup{Label: segments[i], Hosts: hosts}
	}

	return groups, nil
}

func splitSegments(value string) []string {
	parts := strings.Split(value, ",")
	segments := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			segments = append(segments, trimmed)
		}
	}
	return segments
}

func parseTargetSegment(segment string) (targetRange, error) {
	if strings.Contains(segment, "/") {
		network, prefix, err := parseCIDR(segment)
		if err != nil {
			return targetRange{}, err
		}
		broadcast := network | ^maskFromPrefix(prefix)

		switch prefix {
		case 32:
			return targetRange{network, network}, nil
		case 31:
			return targetRange{network, broadcast}, nil
		default:
			return targetRange{network + 1, broadcast - 1}, nil
		}
	}

	if dash := strings.IndexByte(segment, '-'); dash >= 0 {
		left := strings.TrimSpace(segment[:dash])
		right := strings.TrimSpace(segment[dash+1:])

		start, err := parseIPv4(left)
		if err != nil {
			return targetRange{}, err
		}

		// A dot on the right side means a full "a.b.c.d-e.f.g.h" range;
		// otherwise it's shorthand for "keep the first three octets, vary
		// only the last one" (e.g. "192.168.1.1-254").
		if strings.Contains(right, ".") {
			end, err := parseIPv4(right)
			if err != nil {
				return targetRange{}, err
			}
			if end < start {
				return targetRange{}, code("INVALID_TARGET", ErrInvalidTarget)
			}
			return targetRange{start, end}, nil
		}

		endOctet, err := strconv.Atoi(right)
		if err != nil || endOctet < 0 || endOctet > 255 {
			return targetRange{}, code("INVALID_TARGET", ErrInvalidTarget)
		}
		end := (start &^ 0xFF) | uint32(endOctet)
		if end < start {
			return targetRange{}, code("INVALID_TARGET", ErrInvalidTarget)
		}
		return targetRange{start, end}, nil
	}

	ip, err := parseIPv4(segment)
	if err != nil {
		return targetRange{}, err
	}
	return targetRange{ip, ip}, nil
}
