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

// Em sentidos contrarios ninguem aceitou ainda ser controlado.
func TestOppositeRequestsStillAsk(t *testing.T) {
	ctx := context.Background()
	a, _, pa, _ := pair(t)
	pa.mobile = true
	if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend, Minutes: 60}); err != nil {
		t.Fatal(err)
	}
	e, _ := a.find(ctx, pairID)
	if _, err := a.receive(ctx, e.pairing, message{Action: "request", GrantID: newGrantID(), Terms: Terms{Mode: ModeSend, Minutes: 60}}); err == nil {
		t.Fatal("ficou ativo sem ninguém confirmar")
	}
	if got := node(t, a); got.State != StatePendingOut {
		t.Fatalf("%+v", got)
	}
}
