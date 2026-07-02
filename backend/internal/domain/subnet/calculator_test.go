package subnet

import "testing"

func TestCalculateIPv4CIDR(t *testing.T) {
	result, err := Calculate(CalculateInput{Address: "192.168.0.1", Mask: "24"}, 1024)
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}

	assertEqual(t, result.Network.CIDR, "192.168.0.0/24")
	assertEqual(t, result.Broadcast.Value, "192.168.0.255")
	assertEqual(t, result.HostMin.Value, "192.168.0.1")
	assertEqual(t, result.HostMax.Value, "192.168.0.254")
	assertEqual(t, result.Wildcard.Value, "0.0.0.255")
	assertEqual(t, result.HostsPerNet, uint64(254))
	assertEqual(t, result.ClassName, "Class C")
	assertEqual(t, result.IsPrivate, true)
}

func TestCalculateSubnetSplit(t *testing.T) {
	result, err := Calculate(CalculateInput{Address: "192.168.0.1", Mask: "24", SecondaryMask: "26"}, 1024)
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}

	assertEqual(t, len(result.Subnets), 4)
	assertEqual(t, result.SubnetSummary.SubnetCount, 4)
	assertEqual(t, result.SubnetSummary.TotalUsableHosts, uint64(248))
	assertEqual(t, result.Subnets[0].Network, "192.168.0.0/26")
	assertEqual(t, result.Subnets[1].Network, "192.168.0.64/26")
	assertEqual(t, result.Subnets[2].Network, "192.168.0.128/26")
	assertEqual(t, result.Subnets[3].Network, "192.168.0.192/26")
}

func TestDottedDecimalMask(t *testing.T) {
	result, err := Calculate(CalculateInput{Address: "10.0.0.1", Mask: "255.0.0.0"}, 1024)
	if err != nil {
		t.Fatalf("calculate: %v", err)
	}
	assertEqual(t, result.Netmask.Prefix, 8)
	assertEqual(t, result.Network.CIDR, "10.0.0.0/8")
}

func TestInvalidMask(t *testing.T) {
	if _, err := Calculate(CalculateInput{Address: "192.168.0.1", Mask: "255.0.255.0"}, 1024); err == nil {
		t.Fatal("expected invalid mask error")
	}
}

func TestSuggestPrefix(t *testing.T) {
	suggestion, err := SuggestPrefix(50, "192.168.0.0/24")
	if err != nil {
		t.Fatalf("suggest: %v", err)
	}
	assertEqual(t, suggestion.SuggestedPrefix, 26)
	assertEqual(t, suggestion.SuggestedMask, "255.255.255.192")
	assertEqual(t, suggestion.UsableHosts, uint64(62))
	assertEqual(t, suggestion.WastedHosts, uint64(12))
	assertEqual(t, suggestion.FitsBaseNetwork, true)
}

func assertEqual[T comparable](t *testing.T, got, want T) {
	t.Helper()
	if got != want {
		t.Fatalf("got %v, want %v", got, want)
	}
}
