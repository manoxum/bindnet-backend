package domain

import "testing"

func TestParse(t *testing.T) {
	for raw, want := range map[string]string{" Casa.LAN. ": "casa.lan", "local.com": "local.com", "lan": "lan", "a-1.b": "a-1.b"} {
		if got, err := Parse(raw); err != nil || got != want {
			t.Errorf("Parse(%q) = %q, %v; queria %q", raw, got, err, want)
		}
	}
	for _, raw := range []string{"", ".", "a..b", "-a.com", "a_b", "casa.lan;", "a b", "10.0.0.1", "localhost", "x.localhost",
		"bindnet.casa", "admin.casa", "nginx.casa", "café.pt", "a\n.b"} {
		if got, err := Parse(raw); err == nil {
			t.Errorf("Parse(%q) aceitou %q", raw, got)
		}
	}
}

func TestNames(t *testing.T) {
	defer Set(Legacy)
	Set("casa.lan")
	if Admin() != "admin.bindnet.casa.lan" || Portal() != "bindnet.casa.lan" || Nginx() != "nginx.casa.lan" {
		t.Fatal(Reserved())
	}
	if LocalTLDs("casa.lan") != "casa.lan,local,test,example" || LocalTLDs("local") != "local,test,example" {
		t.Fatal("zonas por omissao erradas")
	}
}
