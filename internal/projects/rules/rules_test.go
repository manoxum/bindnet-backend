package rules

import "testing"

func TestNames(t *testing.T) {
	for _, good := range []string{"loja", "a", "loja-2", "0x"} {
		if !ValidName(good) {
			t.Errorf("%q devia servir", good)
		}
	}
	for _, bad := range []string{"", "Loja", "-a", "a-", "a.b", "a b", "a;b", "$host", "admin", "bindnet", "nginx", "á",
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "a\n"} {
		if ValidName(bad) {
			t.Errorf("%q devia ser recusado", bad)
		}
	}
}

func TestPorts(t *testing.T) {
	t.Setenv("BACKEND_PORT", "8123")
	for _, good := range []int{3000, 4200, 5173, 8000, 8080, 65535} {
		if !ValidPort(good) {
			t.Errorf("a porta %d devia servir", good)
		}
	}
	for _, bad := range []int{-1, 0, 22, 53, 80, 443, 1023, 3306, 5432, 5900, 6379, 8090, 8123, 8531, 8533, 9090, 9222, 27017, 65536} {
		if ValidPort(bad) {
			t.Errorf("a porta %d devia ser recusada", bad)
		}
	}
	for _, bad := range []int{0, 80, 8090, 8123, 9090, 8531, 8533, 70000} {
		if ValidRelayPort(bad) {
			t.Errorf("o encaminhador nao pode ser a porta %d", bad)
		}
	}
	if !ValidRelayPort(41234) {
		t.Error("41234 devia servir ao encaminhador")
	}
}

func TestKeys(t *testing.T) {
	if !ValidKey("0123456789abcdef0123456789abcdef") || ValidKey("") || ValidKey("/home/a") || ValidKey("0123456789ABCDEF0123456789abcdef") {
		t.Fatal("a chave e o resumo em hexadecimal")
	}
}
