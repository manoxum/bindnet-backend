package settings

import "testing"

func TestWiredSettings(t *testing.T) {
	wired := map[string]string{"HOTSPOT_LINK": "wired", "LAN_INTERFACE": "lan0", "INTERNET_INTERFACE": "auto", "WIFI_INTERFACE": "wifi0"}
	if key := MissingRuntimeKey(wired); key != "" {
		t.Fatalf("por cabo nao se pede Wi-Fi, faltou %s", key)
	}
	if got := ClientInterface(wired); got != "lan0" {
		t.Fatalf("interface dos clientes: %s", got)
	}
	if err := checkLink(wired); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]string{
		{"HOTSPOT_LINK": "cabo"},
		{"LAN_INTERFACE": "lan0; x"},
		{"HOTSPOT_LINK": "wired", "LAN_INTERFACE": "net0", "INTERNET_INTERFACE": "net0"},
	} {
		if checkLink(bad) == nil {
			t.Errorf("devia recusar %v", bad)
		}
	}
	if got := ClientInterface(map[string]string{"WIFI_INTERFACE": "wifi0"}); got != "wifi0" {
		t.Fatalf("por Wi-Fi: %s", got)
	}
}
