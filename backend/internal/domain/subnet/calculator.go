package subnet

func Calculate(input CalculateInput, maxSubnets int) (CalculationResult, error) {
	if maxSubnets <= 0 {
		maxSubnets = 1024
	}

	ip, err := parseIPv4(input.Address)
	if err != nil {
		return CalculationResult{}, err
	}

	mask, prefix, err := parseMask(input.Mask)
	if err != nil {
		return CalculationResult{}, err
	}

	result := buildResult(ip, mask, prefix)

	if input.SecondaryMask == "" {
		return result, nil
	}

	secondaryMask, secondaryPrefix, err := parseMask(input.SecondaryMask)
	if err != nil {
		return CalculationResult{}, code("INVALID_SECONDARY_MASK", ErrInvalidSecondaryMask)
	}

	switch {
	case secondaryPrefix > prefix:
		subnets, summary, err := splitSubnets(result.NetworkValue(), secondaryPrefix, secondaryPrefix-prefix, maxSubnets)
		if err != nil {
			return CalculationResult{}, err
		}
		result.Subnets = subnets
		result.SubnetSummary = summary
	case secondaryPrefix < prefix:
		supernet := buildResult(ip, secondaryMask, secondaryPrefix)
		result.Subnets = []SubnetResult{toSubnetResult(supernet)}
		result.SubnetSummary = SubnetSummary{
			Mode:             "supernet",
			SubnetCount:      1,
			TotalUsableHosts: supernet.HostsPerNet,
			Limit:            maxSubnets,
		}
	default:
		result.SubnetSummary = SubnetSummary{Mode: "same-prefix", Limit: maxSubnets}
	}

	return result, nil
}

func buildResult(ip, mask uint32, prefix int) CalculationResult {
	network := ip & mask
	broadcast := network | ^mask
	hostMin, hostMax, hosts := hostRange(network, broadcast, prefix)
	wildcard := ^mask

	return CalculationResult{
		Address:     IPLine{Value: ipv4ToString(ip), Binary: binaryView(ip, prefix)},
		Netmask:     MaskLine{Value: ipv4ToString(mask), Prefix: prefix, Binary: binaryView(mask, prefix)},
		Wildcard:    IPLine{Value: ipv4ToString(wildcard), Binary: binaryView(wildcard, prefix)},
		Network:     NetworkLine{Value: ipv4ToString(network), CIDR: cidr(network, prefix), Binary: binaryView(network, prefix)},
		Broadcast:   IPLine{Value: ipv4ToString(broadcast), Binary: binaryView(broadcast, prefix)},
		HostMin:     IPLine{Value: ipv4ToString(hostMin), Binary: binaryView(hostMin, prefix)},
		HostMax:     IPLine{Value: ipv4ToString(hostMax), Binary: binaryView(hostMax, prefix)},
		HostsPerNet: hosts,
		ClassName:   className(ip),
		IsPrivate:   isPrivate(ip),
		SubnetSummary: SubnetSummary{
			Mode:  "none",
			Limit: 1024,
		},
	}
}

func (r CalculationResult) NetworkValue() uint32 {
	ip, _ := parseIPv4(r.Network.Value)
	return ip
}

func hostRange(network, broadcast uint32, prefix int) (uint32, uint32, uint64) {
	switch prefix {
	case 32:
		return network, network, 1
	case 31:
		return network, broadcast, 2
	default:
		return network + 1, broadcast - 1, (uint64(1) << (32 - prefix)) - 2
	}
}

func splitSubnets(baseNetwork uint32, secondaryPrefix, extraBits, maxSubnets int) ([]SubnetResult, SubnetSummary, error) {
	count := 1 << extraBits
	if count > maxSubnets {
		return nil, SubnetSummary{}, code("SUBNET_LIMIT_EXCEEDED", ErrSubnetLimitExceeded)
	}

	step := uint32(1)
	if secondaryPrefix < 32 {
		step = uint32(1) << (32 - secondaryPrefix)
	}

	subnets := make([]SubnetResult, 0, count)
	var total uint64
	mask := maskFromPrefix(secondaryPrefix)
	for i := 0; i < count; i++ {
		network := baseNetwork + uint32(i)*step
		item := toSubnetResult(buildResult(network, mask, secondaryPrefix))
		subnets = append(subnets, item)
		total += item.HostsPerNet
	}

	return subnets, SubnetSummary{
		Mode:             "subnet",
		SubnetCount:      count,
		TotalUsableHosts: total,
		Limit:            maxSubnets,
	}, nil
}

func toSubnetResult(result CalculationResult) SubnetResult {
	return SubnetResult{
		Network:     result.Network.CIDR,
		Broadcast:   result.Broadcast.Value,
		HostMin:     result.HostMin.Value,
		HostMax:     result.HostMax.Value,
		HostsPerNet: result.HostsPerNet,
	}
}

func SuggestPrefix(requiredHosts uint64, baseNetwork string) (HostSuggestion, error) {
	if requiredHosts == 0 {
		return HostSuggestion{}, code("INVALID_REQUIRED_HOSTS", ErrInvalidRequiredHosts)
	}

	prefix := -1
	var usable uint64
	for candidate := 32; candidate >= 0; candidate-- {
		_, _, hosts := hostRange(0, ^maskFromPrefix(candidate), candidate)
		if hosts >= requiredHosts {
			prefix = candidate
			usable = hosts
			break
		}
	}
	if prefix == -1 {
		return HostSuggestion{}, code("INVALID_REQUIRED_HOSTS", ErrInvalidRequiredHosts)
	}

	fits := true
	if baseNetwork != "" {
		_, basePrefix, err := parseCIDR(baseNetwork)
		if err != nil {
			return HostSuggestion{}, err
		}
		fits = prefix >= basePrefix
	}

	return HostSuggestion{
		RequiredHosts:   requiredHosts,
		SuggestedPrefix: prefix,
		SuggestedMask:   ipv4ToString(maskFromPrefix(prefix)),
		UsableHosts:     usable,
		WastedHosts:     usable - requiredHosts,
		FitsBaseNetwork: fits,
	}, nil
}

func parseCIDR(value string) (uint32, int, error) {
	ipPart := value
	maskPart := ""
	for i, ch := range value {
		if ch == '/' {
			ipPart = value[:i]
			maskPart = value[i+1:]
			break
		}
	}
	if maskPart == "" {
		return 0, 0, code("INVALID_MASK", ErrInvalidMask)
	}
	ip, err := parseIPv4(ipPart)
	if err != nil {
		return 0, 0, err
	}
	_, prefix, err := parseMask(maskPart)
	if err != nil {
		return 0, 0, err
	}
	return ip & maskFromPrefix(prefix), prefix, nil
}
