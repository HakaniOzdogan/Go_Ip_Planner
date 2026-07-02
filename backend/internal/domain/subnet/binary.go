package subnet

import "fmt"

func binaryView(value uint32, prefix int) BinaryView {
	fullNoDots := fmt.Sprintf("%032b", value)
	octets := []string{
		fullNoDots[0:8],
		fullNoDots[8:16],
		fullNoDots[16:24],
		fullNoDots[24:32],
	}
	return BinaryView{
		Full:        fmt.Sprintf("%s.%s.%s.%s", octets[0], octets[1], octets[2], octets[3]),
		Octets:      octets,
		PrefixBits:  prefix,
		NetworkPart: fullNoDots[:prefix],
		HostPart:    fullNoDots[prefix:],
	}
}
