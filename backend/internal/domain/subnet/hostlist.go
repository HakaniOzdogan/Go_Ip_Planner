package subnet

// MinScanPrefix caps scannable networks at /24 (254 hosts) to keep network
// scans bounded and fast.
const MinScanPrefix = 24

// HostList expands a CIDR block into its usable host addresses.
func HostList(value string) ([]string, error) {
	network, prefix, err := parseCIDR(value)
	if err != nil {
		return nil, err
	}
	if prefix < MinScanPrefix {
		return nil, code("NETWORK_TOO_LARGE", ErrNetworkTooLarge)
	}

	broadcast := network | ^maskFromPrefix(prefix)

	switch prefix {
	case 32:
		return []string{ipv4ToString(network)}, nil
	case 31:
		return []string{ipv4ToString(network), ipv4ToString(broadcast)}, nil
	}

	hosts := make([]string, 0, broadcast-network-1)
	for ip := network + 1; ip < broadcast; ip++ {
		hosts = append(hosts, ipv4ToString(ip))
	}
	return hosts, nil
}
