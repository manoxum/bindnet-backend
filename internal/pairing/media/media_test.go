package media

import (
	"net/netip"
	"slices"
	"testing"
)

func TestRulesNeedOneMediumPerSession(t *testing.T) {
	rules := Rules{Services: []string{USB, Gateway, USB}, Control: []string{Bluetooth}, Display: []string{Network}}
	if err := rules.Clean(); err != nil || !slices.Equal(rules.Services, []string{Gateway, USB}) {
		t.Fatal(rules, err)
	}
	for _, bad := range []Rules{{Services: all, Control: all}, {Services: all, Control: all, Display: []string{"satelite"}}} {
		if bad.Clean() == nil {
			t.Fatalf("aceitou %+v", bad)
		}
	}
}

// O rato e o teclado nunca passam pela internet sem o dono o escolher.
func TestDefaultKeepsControlOffTheInternet(t *testing.T) {
	rules := Default()
	if slices.Contains(rules.Control, Gateway) || slices.Contains(rules.Display, Gateway) || !slices.Contains(rules.Services, Gateway) {
		t.Fatal(rules)
	}
	if got := parse("lixo", rules.Control); !slices.Equal(got, rules.Control) {
		t.Fatal(got)
	}
}

func TestMediumOfAnAddress(t *testing.T) {
	Learn([]Cable{{netip.MustParsePrefix("192.168.42.0/24"), USB}, {netip.MustParsePrefix("10.5.0.0/24"), Bluetooth}})
	defer Learn(nil)
	for address, kind := range map[string]string{"192.168.42.9": USB, "::ffff:192.168.42.9": USB, "10.5.0.2": Bluetooth, "192.168.1.4": Network, "": Network} {
		if got := Of(address); got != kind {
			t.Errorf("%s: %s", address, got)
		}
	}
}
