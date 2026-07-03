package subnet

type CalculateInput struct {
	Address       string `json:"address"`
	Mask          string `json:"mask"`
	SecondaryMask string `json:"secondaryMask"`
}

type CalculationResult struct {
	Address       IPLine         `json:"address"`
	Netmask       MaskLine       `json:"netmask"`
	Wildcard      IPLine         `json:"wildcard"`
	Network       NetworkLine    `json:"network"`
	Broadcast     IPLine         `json:"broadcast"`
	HostMin       IPLine         `json:"hostMin"`
	HostMax       IPLine         `json:"hostMax"`
	HostsPerNet   uint64         `json:"hostsPerNet"`
	ClassName     string         `json:"className"`
	IsPrivate     bool           `json:"isPrivate"`
	Subnets       []SubnetResult `json:"subnets"`
	SubnetSummary SubnetSummary  `json:"subnetSummary"`
}

type IPLine struct {
	Value  string     `json:"value"`
	Binary BinaryView `json:"binary"`
}

type MaskLine struct {
	Value  string     `json:"value"`
	Prefix int        `json:"prefix"`
	Binary BinaryView `json:"binary"`
}

type NetworkLine struct {
	Value  string     `json:"value"`
	CIDR   string     `json:"cidr"`
	Binary BinaryView `json:"binary"`
}

type BinaryView struct {
	Full        string   `json:"full"`
	Octets      []string `json:"octets"`
	PrefixBits  int      `json:"prefixBits"`
	NetworkPart string   `json:"networkPart"`
	HostPart    string   `json:"hostPart"`
}

type SubnetResult struct {
	Network     string `json:"network"`
	Broadcast   string `json:"broadcast"`
	HostMin     string `json:"hostMin"`
	HostMax     string `json:"hostMax"`
	HostsPerNet uint64 `json:"hostsPerNet"`
}

type SubnetSummary struct {
	Mode             string `json:"mode"`
	SubnetCount      int    `json:"subnetCount"`
	TotalUsableHosts uint64 `json:"totalUsableHosts"`
	Limit            int    `json:"limit"`
	Truncated        bool   `json:"truncated"`
}

type HostSuggestion struct {
	RequiredHosts   uint64 `json:"requiredHosts"`
	SuggestedPrefix int    `json:"suggestedPrefix"`
	SuggestedMask   string `json:"suggestedMask"`
	UsableHosts     uint64 `json:"usableHosts"`
	WastedHosts     uint64 `json:"wastedHosts"`
	FitsBaseNetwork bool   `json:"fitsBaseNetwork"`
}
