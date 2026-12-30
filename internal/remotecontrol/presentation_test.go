package remotecontrol

import (
	"slices"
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

// A primeira falha repete-se em segundos; so a insistencia alarga a espera, ate ao teto de cada uso.
func TestGatewayBacksOff(t *testing.T) {
	waits := func(data bool) []time.Duration {
		pace, now, last := map[string]attempt{}, time.Now(), time.Duration(0)
		found := []time.Duration{}
		for at := time.Duration(0); at < 30*time.Minute; at += 5 * time.Second {
			if due(pace, candidate{pairing.Pairing{ID: pairID}, data}, now.Add(at)) {
				found, last = append(found, at-last), at
			}
		}
		return found[1:]
	}
	s := time.Second
	for name, c := range map[string]struct{ got, want []time.Duration }{
		"leva dados":   {waits(true)[:6], []time.Duration{5 * s, 10 * s, 20 * s, 40 * s, 60 * s, 60 * s}},
		"so apresenta": {waits(false)[:8], []time.Duration{5 * s, 10 * s, 20 * s, 40 * s, 80 * s, 160 * s, 300 * s, 300 * s}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s: %v", name, c.got)
		}
	}
}
