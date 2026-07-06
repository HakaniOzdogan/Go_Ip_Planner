package subnet

import "testing"

func TestExpandTargetsCIDRSlash30(t *testing.T) {
	groups, err := ExpandTargets("192.168.0.0/30")
	if err != nil {
		t.Fatalf("expand targets: %v", err)
	}

	assertEqual(t, len(groups), 1)
	assertEqual(t, len(groups[0].Hosts), 2)
	assertEqual(t, groups[0].Hosts[0], "192.168.0.1")
	assertEqual(t, groups[0].Hosts[1], "192.168.0.2")
}

func TestExpandTargetsCIDRSlash31(t *testing.T) {
	groups, err := ExpandTargets("192.168.0.0/31")
	if err != nil {
		t.Fatalf("expand targets: %v", err)
	}

	assertEqual(t, len(groups[0].Hosts), 2)
	assertEqual(t, groups[0].Hosts[0], "192.168.0.0")
	assertEqual(t, groups[0].Hosts[1], "192.168.0.1")
}

func TestExpandTargetsFullRange(t *testing.T) {
	groups, err := ExpandTargets("10.0.0.1-10.0.0.3")
	if err != nil {
		t.Fatalf("expand targets: %v", err)
	}

	assertEqual(t, len(groups[0].Hosts), 3)
	assertEqual(t, groups[0].Hosts[0], "10.0.0.1")
	assertEqual(t, groups[0].Hosts[2], "10.0.0.3")
}

func TestExpandTargetsShorthandRange(t *testing.T) {
	groups, err := ExpandTargets("192.168.1.1-3")
	if err != nil {
		t.Fatalf("expand targets: %v", err)
	}

	assertEqual(t, len(groups[0].Hosts), 3)
	assertEqual(t, groups[0].Hosts[0], "192.168.1.1")
	assertEqual(t, groups[0].Hosts[1], "192.168.1.2")
	assertEqual(t, groups[0].Hosts[2], "192.168.1.3")
}

func TestExpandTargetsCombinesMultipleSegmentsInOrder(t *testing.T) {
	groups, err := ExpandTargets("192.168.1.0/30, 10.0.0.5")
	if err != nil {
		t.Fatalf("expand targets: %v", err)
	}

	assertEqual(t, len(groups), 2)
	assertEqual(t, groups[0].Hosts[0], "192.168.1.1")
	assertEqual(t, groups[0].Hosts[1], "192.168.1.2")
	assertEqual(t, groups[1].Hosts[0], "10.0.0.5")
}

func TestExpandTargetsRejectsInvertedRange(t *testing.T) {
	_, err := ExpandTargets("192.168.1.10-5")
	if err == nil {
		t.Fatal("expected error for a range whose end precedes its start")
	}
}

func TestExpandTargetsRejectsOversizedSingleNetwork(t *testing.T) {
	_, err := ExpandTargets("10.0.0.0/16")
	if err == nil {
		t.Fatal("expected error for a network larger than MaxScanHosts")
	}
}

func TestExpandTargetsRejectsOversizedCombinedTotal(t *testing.T) {
	_, err := ExpandTargets("10.0.0.0/20, 10.16.0.0/20, 10.32.0.0/20")
	if err == nil {
		t.Fatal("expected error when combined targets exceed MaxScanHosts")
	}
}
