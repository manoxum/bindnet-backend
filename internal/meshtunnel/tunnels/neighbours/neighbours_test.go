package neighbours

import (
	"strings"
	"testing"
)

func TestRulesKeepOwnAndHotspotOpen(t *testing.T) {
	rules := New([]string{"192.168.1.20", "192.168.12.1", "127.0.0.1", "nao-e-ip; allow all"}, "192.168.12.1", []string{"192.168.12.50", "10.8.0.4", "192.168.1.20", "x"}).Rules()
	for _, want := range []string{"allow 192.168.1.20;", "deny 192.168.1.0/24;", "deny 192.168.12.50;", "deny 10.8.0.4;"} {
		if !strings.Contains(rules, want) {
			t.Errorf("falta %q:\n%s", want, rules)
		}
	}
	for _, bad := range []string{"192.168.12.0", "192.168.12.1;", "127.0.0", "allow all", "deny 192.168.1.20;"} {
		if strings.Contains(rules, bad) {
			t.Errorf("nao podia ter %q:\n%s", bad, rules)
		}
	}
	// A primeira regra que serve decide: o proprio computador antes da rede dele.
	if strings.Index(rules, "allow") > strings.Index(rules, "deny") {
		t.Errorf("ordem errada:\n%s", rules)
	}
	if (List{}).Rules() != "" {
		t.Error("sem enderecos conhecidos nao ha regras")
	}
}
