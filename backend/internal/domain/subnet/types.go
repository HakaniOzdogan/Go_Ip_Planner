package subnet

type CalculateInput struct {
	Address       string
	Mask          string
	SecondaryMask string
}

type CalculationResult struct {
	Address       IPLine
	Netmask       MaskLine
	Wildcard      IPLine
	Network       NetworkLine
	Broadcast     IPLine
	HostMin       IPLine
	HostMax       IPLine
	HostsPerNet   uint64
	ClassName     string
	IsPrivate     bool
	Subnets       []SubnetResult
	SubnetSummary SubnetSummary
}

type IPLine struct {
	Value  string
	Binary BinaryView
}

type MaskLine struct {
	Value  string
	Prefix int
	Binary BinaryView
}

type NetworkLine struct {
	Value  string
	CIDR   string
	Binary BinaryView
}

type BinaryView struct {
	Full        string
	Octets      []string
	PrefixBits  int
	NetworkPart string
	HostPart    string
}

type SubnetResult struct {
	Network     string
	Broadcast   string
	HostMin     string
	HostMax     string
	HostsPerNet uint64
}

type SubnetSummary struct {
	Mode             string
	SubnetCount      int
	TotalUsableHosts uint64
	Limit            int
	Truncated        bool
}

type HostSuggestion struct {
	RequiredHosts  uint64
	SuggestedPrefix int
	SuggestedMask   string
	UsableHosts     uint64
	WastedHosts     uint64
	FitsBaseNetwork bool
}
