package subnet

import (
	"math/bits"
	"net/netip"
	"strconv"
	"strings"
)

func parseIPv4(value string) (uint32, error) {
	addr, err := netip.ParseAddr(strings.TrimSpace(value))
	if err != nil {
		return 0, code("INVALID_IP", ErrInvalidIP)
	}
	if !addr.Is4() {
		return 0, code("UNSUPPORTED_IP_VERSION", ErrUnsupportedIPVersion)
	}
	octets := addr.As4()
	return uint32(octets[0])<<24 | uint32(octets[1])<<16 | uint32(octets[2])<<8 | uint32(octets[3]), nil
}

func parseMask(value string) (uint32, int, error) {
	value = strings.TrimSpace(value)
	value = strings.TrimPrefix(value, "/")
	if value == "" {
		return 0, 0, code("INVALID_MASK", ErrInvalidMask)
	}

	if strings.Contains(value, ".") {
		mask, err := parseIPv4(value)
		if err != nil {
			return 0, 0, code("INVALID_MASK", ErrInvalidMask)
		}
		if !isContiguousMask(mask) {
			return 0, 0, code("NON_CONTIGUOUS_MASK", ErrNonContiguousMask)
		}
		return mask, bits.OnesCount32(mask), nil
	}

	prefix, err := strconv.Atoi(value)
	if err != nil || prefix < 0 || prefix > 32 {
		return 0, 0, code("INVALID_MASK", ErrInvalidMask)
	}
	return maskFromPrefix(prefix), prefix, nil
}

func maskFromPrefix(prefix int) uint32 {
	if prefix == 0 {
		return 0
	}
	return ^uint32(0) << (32 - prefix)
}

func isContiguousMask(mask uint32) bool {
	inverted := ^mask
	return inverted&(inverted+1) == 0
}
