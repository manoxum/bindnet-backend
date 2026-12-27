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

// O rato e o teclado nunca passam pelo gateway sem o dono o escolher; a
// internet direta vem aceite nas tres sessoes.
func TestDefaultKeepsControlOffTheGateway(t *testing.T) {
	rules := Default()
	if slices.Contains(rules.Control, Gateway) || slices.Contains(rules.Display, Gateway) || !slices.Contains(rules.Services, Gateway) {
		t.Fatal(rules)
	}
	for _, list := range [][]string{rules.Services, rules.Control, rules.Display} {
		if !slices.Contains(list, P2P) {
			t.Fatal("sem internet direta", rules)
		}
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

// A internet direta nao e um meio local; um meio de um no mais novo ignora-se.
func TestDirectInternetIsNotALocalMedium(t *testing.T) {
	if Direct([]string{P2P}) || Direct([]string{P2P, Gateway}) || !Direct([]string{P2P, Network}) {
		t.Fatal("p2p contou como meio local")
	}
	if got := Known([]string{"satelite", P2P, USB}); !slices.Equal(got, []string{P2P, USB}) {
		t.Fatal(got)
	}
}

// Um Bindnet antigo recebe a lista que ja percebia.
func TestOfferedMediaByPeer(t *testing.T) {
	services := []string{P2P, Gateway, Network}
	if got := Offered(services, false); !slices.Equal(got, []string{Gateway, Network}) {
		t.Fatal("antigo:", got)
	}
	if got := Offered(services, true); !slices.Equal(got, services) {
		t.Fatal("novo:", got)
	}
}
