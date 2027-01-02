package remotecontrol

import (
	"slices"
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
)

func TestTermsOnlyNarrow(t *testing.T) {
	asked := Terms{Mode: ModeBoth, Minutes: 60}
	for name, c := range map[string]struct {
		terms Terms
		ok    bool
	}{
		"igual":           {asked, true},
		"menos tempo":     {Terms{Mode: ModeSend, Minutes: 15}, true},
		"mais tempo":      {Terms{Mode: ModeSend, Minutes: 61}, false},
		"sem prazo":       {Terms{Mode: ModeBoth}, false},
		"ecra não pedido": {Terms{Mode: ModeBoth, Minutes: 60, Screen: true}, false},
	} {
		if c.terms.within(asked) != c.ok {
			t.Errorf("%s: devia ser %v", name, c.ok)
		}
	}
	if (Terms{Mode: ModeReceive}).within(Terms{Mode: ModeSend}) {
		t.Error("o sentido não pode inverter")
	}
}

func TestLayoutValidate(t *testing.T) {
	if err := (Layout{Side: "left", ADBSerial: "192.168.1.5:5555"}).validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Layout{{Side: "meio"}, {Position: -1}, {ADBSerial: "-H"}, {ADBSerial: "a b"}} {
		if bad.validate() == nil {
			t.Errorf("devia ser recusado: %+v", bad)
		}
	}
}

// Vale a menor das validades: a do controle ou a do emparelhamento.
func TestValidity(t *testing.T) {
	now := time.Now()
	at := func(hours int) *time.Time { v := now.Add(time.Duration(hours) * time.Hour); return &v }
	for name, c := range map[string]struct{ pairing, control, until *time.Time }{
		"sem prazo":            {nil, nil, nil},
		"controle acaba antes": {at(5), at(1), at(1)},
		"emparelhamento antes": {at(1), at(5), at(1)},
		"controle expirado":    {nil, at(-1), at(-1)},
		"ambos expirados":      {at(-1), nil, at(-1)},
	} {
		p := pairing.Pairing{State: pairing.StateActive, ExpiresAt: c.pairing}
		node := newNode(p, Grant{State: StateActive, ExpiresAt: c.control}, now)
		live := c.until == nil || c.until.After(now)
		if (node.State == StateActive) != live || (node.ExpiresAt == nil) != (c.until == nil) || (c.until != nil && !node.ExpiresAt.Equal(*c.until)) {
			t.Errorf("%s: %s até %v", name, node.State, node.ExpiresAt)
		}
	}
	if newNode(pairing.Pairing{State: pairing.StateRevokedRemote}, Grant{State: StateActive}, now).State == StateActive {
		t.Error("revogado não pode controlar")
	}
}

func TestHostsLeaveGatewayOut(t *testing.T) {
	p := pairing.Pairing{Channels: []string{"10.0.0.2:8531", "https://casa.exemplo.com"}, ManualChannels: []string{"10.0.0.2:80", "[fe80::1]:8531"}}
	if got := hosts(p); !slices.Equal(got, []string{"10.0.0.2", "fe80::1"}) {
		t.Fatal(got)
	}
}

// O app Android tem de derivar o mesmo valor, e um acordo novo muda a chave.
func TestControlKeyVector(t *testing.T) {
	const shared, grant = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "00112233445566778899aabbccddeeff"
	if got := controlKey(shared, grant); got != "0038d00282c611f0ca25a1b687067c850df6fdd36ee6ce98e185cdad88413873" {
		t.Fatal(got)
	}
	if controlKey(shared, grant) == controlKey(shared, "outro") {
		t.Fatal("a chave não depende do acordo")
	}
}

func TestTunnelsForPhonesAndDirectComputers(t *testing.T) {
	phone := pairing.Pairing{ID: "celular", State: pairing.StateActive, Mobile: true, SharedKey: "aa", Role: pairing.RoleIssuer, PeerName: "Celular"}
	computer, revoked := phone, phone
	computer.ID, computer.Mobile, revoked.State = "computador", false, pairing.StateRevokedRemote
	entries, both := []entry{{pairing: phone}, {pairing: computer}, {pairing: revoked}}, map[string]bool{"computador": true}
	got := agentTunnels(entries, nil, time.Now())
	if len(got) != 1 || !got[0].Issuer || got[0].Name != "Celular" || got[0].Entrance != "" || len(got[0].Asks) != 64 {
		t.Fatal(got)
	}
	// Entre computadores so pela internet direta, e so se os dois a aceitam.
	got = agentTunnels(entries, both, time.Now())
	if len(got) != 2 || got[1].Node != "computador" || len(got[1].Entrance) != 64 || got[1].Asks != "" || len(got[1].Media) != 1 || got[1].Media[0] != "p2p" {
		t.Fatal(got)
	}
}

// Pedidos cruzados: os dois quiseram o mesmo, vale o mais estreito.
func TestCrossedRequestsMeet(t *testing.T) {
	mine := Terms{Mode: ModeSend, Minutes: 60}
	for name, c := range map[string]struct {
		mine, theirs, common Terms
		ok                   bool
	}{
		"iguais":              {mine, mine, mine, true},
		"o dele e mais curto": {mine, Terms{Mode: ModeSend, Minutes: 15}, Terms{Mode: ModeSend, Minutes: 15}, true},
		"o dele e mais longo": {mine, Terms{Mode: ModeSend, Screen: true}, mine, true},
		"uma so sessao":       {Terms{Mode: ModeSend, Minutes: onceMinutes}, mine, Terms{Mode: ModeSend, Minutes: onceMinutes}, true},
		"eu quis os dois":     {Terms{Mode: ModeBoth, Minutes: 60}, mine, mine, true},
		"ele quis os dois":    {mine, Terms{Mode: ModeBoth, Minutes: 60}, mine, true},
		"sentido contrario":   {mine, Terms{Mode: ModeReceive, Minutes: 60}, Terms{}, false},
	} {
		for _, state := range []string{StatePendingOut, StatePlanned} {
			common, ok := Grant{State: state, Terms: c.mine}.meet(c.theirs)
			if ok != c.ok || ok && common != c.common {
				t.Errorf("%s (%s): %+v %v", name, state, common, ok)
			}
		}
	}
	for _, state := range []string{StateNone, StatePendingIn, StateActive, StateEnded, StateDeclined} {
		if _, ok := (Grant{State: state, Terms: mine}).meet(mine); ok {
			t.Errorf("em %s ninguém pediu daqui", state)
		}
	}
}

func TestAnOverAgreementIsOnlyOverForComputers(t *testing.T) {
	now := time.Now()
	past, live := now.Add(-time.Minute), pairing.Pairing{State: pairing.StateActive}
	phone := live
	phone.Mobile = true
	for name, c := range map[string]struct {
		grant Grant
		with  pairing.Pairing
		over  bool
	}{
		"encerrado":              {Grant{State: StateEnded}, live, true},
		"recusado":               {Grant{State: StateDeclined}, live, true},
		"fora de prazo":          {Grant{State: StateActive, ExpiresAt: &past}, live, true},
		"em vigor":               {Grant{State: StateActive}, live, false},
		"por responder":          {Grant{State: StatePendingIn}, live, false},
		"pedido daqui":           {Grant{State: StatePendingOut}, live, false},
		"encerrado, com celular": {Grant{State: StateEnded}, phone, false},
	} {
		if c.grant.over(c.with, now) != c.over {
			t.Errorf("%s: devia ser %v", name, c.over)
		}
	}
}
