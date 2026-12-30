package huawei

import "testing"

func TestParseDHCPUsers(t *testing.T) {
	text := "IP              MAC                Lease                HostName\n" +
		"192.168.1.10    aa:bb:cc:dd:ee:ff  2026-01-01 10:00:00  phone1\n" +
		"192.168.1.11    11:22:33:44:55:66  2026-01-01 10:05:00  *\n"
	clients := parseDHCPUsers(text)
	if len(clients) != 2 {
		t.Fatalf("got %d clients", len(clients))
	}
	if clients[0].MAC != "aa:bb:cc:dd:ee:ff" || clients[0].IP != "192.168.1.10" || clients[0].Hostname != "phone1" || !clients[0].Wired {
		t.Fatalf("got %+v", clients[0])
	}
	if clients[1].Hostname != "*" {
		t.Fatalf("got %+v", clients[1])
	}
}

func TestMergeClientsDropsDuplicateMAC(t *testing.T) {
	dhcp := []Client{{MAC: "aa:bb:cc:dd:ee:ff", IP: "192.168.1.10", Wired: true}}
	wifi := []Client{{MAC: "aa:bb:cc:dd:ee:ff", IP: "192.168.1.10", Wired: false}, {MAC: "11:22:33:44:55:66", IP: "192.168.1.20"}}
	merged := mergeClients(dhcp, wifi)
	if len(merged) != 2 {
		t.Fatalf("got %d", len(merged))
	}
	if !merged[0].Wired {
		t.Fatal("a primeira entrada (DHCP) devia ganhar sobre a duplicata Wi-Fi")
	}
}

func TestParseFilterState(t *testing.T) {
	text := "Mac filter mode : permit\n" +
		"aa:bb:cc:dd:ee:ff\n" +
		"11:22:33:44:55:66\n"
	state := parseFilterState(text)
	if state.Mode != FilterAllow {
		t.Fatalf("got mode %q", state.Mode)
	}
	if len(state.Entries) != 2 || state.Entries[0] != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("got %+v", state.Entries)
	}
}

func TestParseFilterStateOff(t *testing.T) {
	state := parseFilterState("Mac filter mode : disable\n")
	if state.Mode != FilterOff || len(state.Entries) != 0 {
		t.Fatalf("got %+v", state)
	}
}
