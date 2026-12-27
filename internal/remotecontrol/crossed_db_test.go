package remotecontrol

import (
	"context"
	"testing"

	"bindnet/backend/internal/pairing"
)

// Ao emparelhar, os dois lados escolhem a mesma sessao: ninguem confirma duas vezes.
func TestBothSidesAskForTheSameSession(t *testing.T) {
	ctx := context.Background()
	a, _, pa, _ := pair(t)
	pa.mobile = true
	for _, s := range []*Service{a, a.Displays()} {
		if _, err := s.Request(ctx, pairID, Terms{Mode: ModeSend, Minutes: 60}); err != nil {
			t.Fatal(err)
		}
		e, _ := s.find(ctx, pairID)
		first, again := newGrantID(), newGrantID()
		// O celular pede com mais: fica o que os dois quiseram.
		given, err := s.receive(ctx, e.pairing, message{Action: "request", GrantID: first, Terms: Terms{Mode: ModeReceive, Screen: true}})
		if err != nil || !given.Accepted {
			t.Fatalf("%+v %v", given, err)
		}
		if got := node(t, s); got.State != StateActive || got.Minutes != 60 || got.Mode != ModeSend {
			t.Fatalf("%+v", got)
		}
		// Repetir o pedido com a sessao ativa nao a corta.
		if _, err := s.receive(ctx, e.pairing, message{Action: "request", GrantID: again, Terms: Terms{Mode: ModeReceive, Minutes: 15}}); err != nil {
			t.Fatal(err)
		}
		if e, _ := s.find(ctx, pairID); e.grant.ID != first || e.grant.State != StateActive {
			t.Fatalf("a chave mudou a meio: %+v", e.grant)
		}
	}
}

// Entre computadores: um pediu com o emparelhamento ainda por aceitar.
func TestPlannedMeetsTheOtherRequest(t *testing.T) {
	ctx := context.Background()
	a, b, pa, _ := pair(t)
	pa.state = pairing.StatePendingOut
	if got, err := a.Request(ctx, pairID, Terms{Mode: ModeSend, Minutes: 60}); err != nil || got.State != StatePlanned {
		t.Fatalf("%+v %v", got, err)
	}
	pa.state = pairing.StateActive
	if got, err := b.Request(ctx, pairID, Terms{Mode: ModeReceive, Minutes: 15}); err != nil || got.State != StateActive || got.Minutes != 15 {
		t.Fatalf("%+v %v", got, err)
	}
	mine, theirs := node(t, a), node(t, b)
	if mine.State != StateActive || mine.Minutes != 15 || theirs.Mode != ModeReceive || mine.Grant.ID != theirs.Grant.ID {
		t.Fatalf("%+v / %+v", mine, theirs)
	}
}

// Aceite o emparelhamento, ainda se compara o codigo: o pedido espera, nao se perde.
func TestARequestWaitsForTheCode(t *testing.T) {
	ctx := context.Background()
	a, _, pa, _ := pair(t)
	pa.mobile, pa.state = true, pairing.StateConfirming
	for _, s := range []*Service{a, a.Displays()} {
		if got, err := s.Request(ctx, pairID, Terms{Mode: ModeSend}); err != nil || got.State != StatePlanned {
			t.Fatalf("%+v %v", got, err)
		}
	}
	pa.state = pairing.StateActive
	for _, s := range []*Service{a, a.Displays()} {
		s.settle(ctx)
		e, _ := s.find(ctx, pairID)
		if view := phoneViewOf(e); view.State != StatePendingIn || view.Mode != ModeReceive {
			t.Fatalf("o celular tinha de ver o pedido: %+v", view)
		}
	}
}

// O dono ja aceitou, ao emparelhar, o que o celular pedia: so falta o celular.
func TestThePhoneConfirmsTheRest(t *testing.T) {
	ctx := context.Background()
	a, _, pa, _ := pair(t)
	pa.mobile = true
	if _, err := a.Request(ctx, pairID, Terms{Mode: ModeBoth, Screen: true}); err != nil {
		t.Fatal(err)
	}
	e, _ := a.find(ctx, pairID)
	given, err := a.receive(ctx, e.pairing, message{Action: "request", GrantID: newGrantID(), Terms: Terms{Mode: ModeSend, Minutes: 60, Screen: true}})
	if got := node(t, a); err != nil || given.Accepted || got.State != StatePendingOut || got.Mode != ModeBoth {
		t.Fatalf("%+v %+v %v", given, got, err)
	}
	if _, err := a.receive(ctx, e.pairing, message{Action: "accept", GrantID: e.grant.ID, Terms: Terms{Mode: ModeBoth, Screen: true}}); err != nil {
		t.Fatal(err)
	}
	if got := node(t, a); got.State != StateActive || got.Mode != ModeBoth {
		t.Fatalf("%+v", got)
	}
}

// O celular deixou, ao emparelhar, que os dois se controlem: nao se volta a perguntar nada.
func TestThePhoneAllowedBothWaysWhilePairing(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		here, phone, want string
		paired            bool
		state             string
	}{
		{ModeBoth, ModeBoth, ModeBoth, true, StateActive},
		{ModeSend, ModeReceive, ModeSend, true, StateActive},
		{ModeReceive, ModeBoth, ModeReceive, true, StateActive}, // aqui so se quis um sentido
		{ModeSend, ModeBoth, ModeBoth, false, StatePendingIn},   // pede mais do que se ofereceu
	} {
		a, _, pa, _ := pair(t)
		pa.mobile = true
		if _, err := a.Request(ctx, pairID, Terms{Mode: c.here, Screen: true}); err != nil {
			t.Fatal(err)
		}
		e, _ := a.find(ctx, pairID)
		given, err := a.receive(ctx, e.pairing, message{Action: "request", GrantID: newGrantID(), Paired: c.paired, Terms: Terms{Mode: c.phone, Screen: true}})
		if got := node(t, a); err != nil || got.State != c.state || got.Mode != c.want || given.Accepted != (c.state == StateActive) {
			t.Fatalf("%+v: %+v %+v %v", c, given, got, err)
		}
	}
}

// Um PIN errado nao incomoda ninguem no celular nem deita fora o acordo que havia.
func TestAWrongSecretKeepsTheOldAgreement(t *testing.T) {
	ctx := context.Background()
	a, _, pa, _ := pair(t)
	pa.mobile = true
	open := func(password string) entry {
		t.Helper()
		if _, err := a.Adjust(ctx, pairID, Terms{Mode: ModeBoth, Screen: true}, password); err != nil {
			t.Fatal(err)
		}
		e, _ := a.find(ctx, pairID)
		if (a.offered(pairID, e.grant.ID).proof != "") != (password != "") {
			t.Fatal("a prova tinha de seguir com o pedido")
		}
		return e
	}
	if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend}); err != nil {
		t.Fatal(err)
	}
	e, _ := a.find(ctx, pairID)
	if _, err := a.receive(ctx, e.pairing, message{Action: "accept", GrantID: e.grant.ID, Terms: Terms{Mode: ModeReceive}}); err != nil {
		t.Fatal(err)
	}
	old := node(t, a).Grant.ID
	e = open("1234")
	if _, err := a.receive(ctx, e.pairing, message{Action: "end", GrantID: e.grant.ID, Reason: "wrong"}); err != nil {
		t.Fatal(err)
	}
	if got := node(t, a); got.State != StateActive || got.Grant.ID != old || got.Mode != ModeSend {
		t.Fatalf("o acordo anterior tinha de voltar: %+v", got)
	}
	// Recusado por uma pessoa, acaba.
	e = open("")
	if _, err := a.receive(ctx, e.pairing, message{Action: "end", GrantID: e.grant.ID}); err != nil {
		t.Fatal(err)
	}
	if got := node(t, a); got.State != StateDeclined {
		t.Fatalf("%+v", got)
	}
}

func crossed(t *testing.T) (*Service, pairing.Pairing) {
	t.Helper()
	ctx := context.Background()
	a, _, pa, _ := pair(t)
	pa.mobile = true
	if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend}); err != nil {
		t.Fatal(err)
	}
	e, _ := a.find(ctx, pairID)
	if _, err := a.receive(ctx, e.pairing, message{Action: "request", GrantID: newGrantID(), Terms: Terms{Mode: ModeSend, Minutes: 60, Screen: true}}); err != nil {
		t.Fatal(err)
	}
	if got := node(t, a); got.State != StatePendingIn || got.Mode != ModeBoth || got.Minutes != 0 {
		t.Fatalf("%+v", got)
	}
	return a, e.pairing
}

func TestOppositeRequestsNeedBothPeople(t *testing.T) {
	ctx := context.Background()
	a, p := crossed(t)
	if got, err := a.Accept(ctx, pairID, Terms{Mode: ModeBoth, Screen: true}); err != nil || got.State != StatePendingOut {
		t.Fatalf("o celular ainda não aceitou ser controlado: %+v %v", got, err)
	}
	if _, err := a.receive(ctx, p, message{Action: "accept", GrantID: node(t, a).Grant.ID, Terms: Terms{Mode: ModeBoth, Screen: true}}); err != nil || node(t, a).State != StateActive {
		t.Fatal(err)
	}
}

func TestAnsweringOnlyThePhonesPart(t *testing.T) {
	ctx := context.Background()
	a, _ := crossed(t)
	if got, err := a.Accept(ctx, pairID, Terms{Mode: ModeReceive, Minutes: 60}); err != nil || got.State != StateActive || got.Mode != ModeReceive {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestRefusingThePhoneKeepsMyRequest(t *testing.T) {
	ctx := context.Background()
	a, p := crossed(t)
	if got, err := a.End(ctx, pairID); err != nil || got.State != StatePendingOut || got.Mode != ModeSend {
		t.Fatalf("%+v %v", got, err)
	}
	if _, err := a.receive(ctx, p, message{Action: "end", GrantID: node(t, a).Grant.ID}); err != nil || node(t, a).State != StateDeclined {
		t.Fatal(err)
	}
}

// O que o celular escolheu ao emparelhar ja foi decidido aqui: nunca volta como pedido.
func TestPairingChoicesNeverComeBackAsARequest(t *testing.T) {
	ctx := context.Background()
	for asked, want := range map[string][2]string{
		"":          {StateNone, ""},
		ModeSend:    {StatePendingOut, ModeSend},
		ModeBoth:    {StatePendingOut, ModeBoth},
		ModeReceive: {StateActive, ModeReceive},
	} {
		a, _, pa, _ := pair(t)
		pa.mobile = true
		if asked != "" {
			if _, err := a.Request(ctx, pairID, Terms{Mode: asked, Screen: true}); err != nil {
				t.Fatal(err)
			}
		}
		e, _ := a.find(ctx, pairID)
		again := message{Action: "request", GrantID: newGrantID(), Paired: true, Terms: Terms{Mode: ModeSend, Screen: true}}
		if _, err := a.receive(ctx, e.pairing, again); err != nil {
			t.Fatal(err)
		}
		if got := node(t, a); got.State != want[0] || got.Mode != want[1] {
			t.Fatalf("aqui quis-se %q: %+v", asked, got)
		}
		again.Paired, again.GrantID = false, newGrantID()
		if _, err := a.receive(ctx, e.pairing, again); err != nil {
			t.Fatal(err)
		}
		if got := node(t, a); asked == "" && got.State != StatePendingIn {
			t.Fatalf("pedido de proposito tem de aparecer: %+v", got)
		}
	}
}

// A senha certa entra mesmo com um pedido por responder, venha ele de que lado vier.
func TestThePasswordEntersWithARequestWaiting(t *testing.T) {
	ctx := context.Background()
	for _, theirs := range []bool{true, false} {
		a, b, _, _ := pair(t)
		if _, err := b.SetPassword(ctx, pairID, "senha-certa-1", true); err != nil {
			t.Fatal(err)
		}
		asker := a
		if theirs {
			asker = b
		}
		if _, err := asker.Request(ctx, pairID, Terms{Mode: ModeSend}); err != nil {
			t.Fatal(err)
		}
		if got, err := a.Request(ctx, pairID, Terms{Mode: ModeSend, Screen: true}, "senha-certa-1"); err != nil || got.State != StateActive {
			t.Fatalf("pedido do dono=%v: %+v %v", theirs, got, err)
		}
		if got := node(t, b); got.State != StateActive || got.Mode != ModeReceive {
			t.Fatalf("%+v", got)
		}
	}
}
