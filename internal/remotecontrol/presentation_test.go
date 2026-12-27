package remotecontrol

import (
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

// Sem base de dados: quem abre o canal pelo gateway, e quando leva dados.
func TestPresentationLevels(t *testing.T) {
	now := time.Now()
	past := now.Add(-time.Minute)
	of := func(list ...string) media.Rules { return media.Rules{Services: list, Control: list, Display: list} }
	make := func(state, grant string, mobile bool, rules media.Rules) entry {
		return entry{pairing.Pairing{ID: pairID, State: state, Mobile: mobile, SharedKey: "ab"}, Grant{State: grant, Media: rules}}
	}
	active := func(rules media.Rules) entry { return make(pairing.StateActive, StateActive, false, rules) }
	expired := active(of(media.P2P))
	expired.grant.ExpiresAt = &past
	for name, c := range map[string]struct {
		control, display entry
		want             level
	}{
		"so p2p apresenta":        {active(of(media.P2P)), entry{}, level{open: true}},
		"gateway leva dados":      {active(of(media.Gateway)), entry{}, level{true, true}},
		"ecra com gateway":        {active(of(media.Network)), active(of(media.Gateway)), level{true, true}},
		"so rede":                 {active(of(media.Network, media.USB)), entry{}, level{}},
		"acordo acabado":          {make(pairing.StateActive, StateEnded, false, of(media.P2P, media.Gateway)), entry{}, level{}},
		"prazo passado":           {expired, entry{}, level{}},
		"emparelhamento revogado": {make(pairing.StateRevokedLocal, StateActive, true, of(media.P2P)), entry{}, level{}},
		"servicos do celular":     {make(pairing.StateActive, StateNone, true, of(media.P2P)), entry{}, level{open: true}},
		"servicos sem p2p":        {make(pairing.StateActive, StateNone, true, of(media.Gateway)), entry{}, level{}},
		"servicos de computador":  {make(pairing.StateActive, StateNone, false, of(media.P2P)), entry{}, level{}},
	} {
		if got := levelOf(c.control, c.display, now); got != c.want {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// So a apresentar, a espera dobra; a levar dados fica no minuto.
func TestGatewayBacksOff(t *testing.T) {
	pace, now := map[string]attempt{}, time.Now()
	c := candidate{pairing: pairing.Pairing{ID: pairID}}
	tries := []time.Duration{}
	for at := time.Duration(0); at < 40*time.Minute; at += 5 * time.Second {
		if due(pace, c, now.Add(at)) {
			tries = append(tries, at)
		}
	}
	waits := []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 8 * time.Minute}
	for i, wait := range waits {
		if tries[i+1]-tries[i] != wait {
			t.Fatal(tries)
		}
	}
	c.data = true
	last := tries[len(tries)-1]
	if !due(pace, c, now.Add(last+gatewayRest)) {
		t.Fatal("com o gateway aceite não se espera mais")
	}
}
