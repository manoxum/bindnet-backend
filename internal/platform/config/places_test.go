package config

import "testing"

func TestTheTunnelPortIsOnlyForThisComputer(t *testing.T) {
	if tunnelAt("nginx:443") != "nginx:8534" || tunnelListen("nginx:443") != "8534" || tunnelListen("127.0.0.1:443") != "127.0.0.1:8534" {
		t.Fatal(tunnelAt("nginx:443"), tunnelListen("nginx:443"), tunnelListen("127.0.0.1:443"))
	}
}
