package subnet

import "testing"

func TestHostListSlash30(t *testing.T) {
	hosts, err := HostList("192.168.0.0/30")
	if err != nil {
		t.Fatalf("host list: %v", err)
	}

	assertEqual(t, len(hosts), 2)
	assertEqual(t, hosts[0], "192.168.0.1")
	assertEqual(t, hosts[1], "192.168.0.2")
}

func TestHostListSlash31(t *testing.T) {
	hosts, err := HostList("192.168.0.0/31")
	if err != nil {
		t.Fatalf("host list: %v", err)
	}

	assertEqual(t, len(hosts), 2)
	assertEqual(t, hosts[0], "192.168.0.0")
	assertEqual(t, hosts[1], "192.168.0.1")
}

func TestHostListRejectsLargeNetwork(t *testing.T) {
	_, err := HostList("192.168.0.0/23")
	if err == nil {
		t.Fatal("expected error for network larger than /24")
	}
}
