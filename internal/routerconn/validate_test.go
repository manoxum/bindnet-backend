package routerconn

import "testing"

func TestValidateMAC(t *testing.T) {
	ok, err := ValidateMAC("AA:BB:CC:DD:EE:FF")
	if err != nil || ok != "aa:bb:cc:dd:ee:ff" {
		t.Fatalf("got %q, %v", ok, err)
	}
	bad := []string{"", "aabbccddeeff", "aa:bb:cc:dd:ee", "zz:bb:cc:dd:ee:ff", "aa:bb:cc:dd:ee:ff; rm -rf /"}
	for _, mac := range bad {
		if _, err := ValidateMAC(mac); err == nil {
			t.Fatalf("devia recusar %q", mac)
		}
	}
}

func TestValidateIP(t *testing.T) {
	ok, err := ValidateIP("192.168.1.10")
	if err != nil || ok != "192.168.1.10" {
		t.Fatalf("got %q, %v", ok, err)
	}
	bad := []string{"", "not-an-ip", "192.168.1.10; firewall rule add"}
	for _, ip := range bad {
		if _, err := ValidateIP(ip); err == nil {
			t.Fatalf("devia recusar %q", ip)
		}
	}
}

func TestValidateHost(t *testing.T) {
	if err := validateHost("192.168.1.1"); err != nil {
		t.Fatal(err)
	}
	if err := validateHost("router.local"); err != nil {
		t.Fatal(err)
	}
	if err := validateHost(""); err == nil {
		t.Fatal("devia recusar vazio")
	}
	if err := validateHost("router; rm -rf /"); err == nil {
		t.Fatal("devia recusar caracteres livres")
	}
}
