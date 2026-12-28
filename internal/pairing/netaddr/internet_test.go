package netaddr

import "testing"

func TestP2PAddress(t *testing.T) {
	for channel, want := range map[string]bool{"203.0.113.7:41822": true, "[2001:db8::1]:41822": true, "203.0.113.7:8531": false, "192.168.1.20:8531": false,
		"10.0.0.2:9000": false, "100.64.0.9:9000": false, "169.254.1.1:80": false, "bindnet.lan:9000": false, "https://bindnet.example.com:8443": false} {
		if P2PAddress(channel) != want {
			t.Error(channel)
		}
	}
}
