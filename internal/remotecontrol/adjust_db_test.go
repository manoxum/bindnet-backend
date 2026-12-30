package remotecontrol

import (
	"context"
	"testing"
	"time"
)

func agreed(t *testing.T, a, b *Service, terms Terms) {
	t.Helper()
	if _, err := a.Request(context.Background(), pairID, terms); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Accept(context.Background(), pairID, terms.reversed()); err != nil {
		t.Fatal(err)
	}
}

// Tirar acesso vale logo, sem o outro lado; ele fica a saber quando responder.
func TestEitherSideTakesAccessAwayAlone(t *testing.T) {
	ctx := context.Background()
	a, b, pa, pb := pair(t)
	agreed(t, a, b, Terms{Mode: ModeBoth, Minutes: 60, Screen: true})
	key, ends := node(t, a).Grant.ID, *node(t, a).ExpiresAt
	pb.offline.Store(true)
	only := Terms{Mode: ModeSend, Minutes: 60, Screen: false} // b deixa de ser controlado
	if got, err := b.Adjust(ctx, pairID, only); err != nil || got.State != StateActive || got.Mode != ModeSend || got.Screen {
		t.Fatalf("%+v %v", got, err)
	}
	time.Sleep(200 * time.Millisecond)
	if node(t, a).Mode != ModeBoth {
		t.Fatal("o aviso nao devia ter chegado")
	}
	pb.offline.Store(false)
	b.settle(ctx)
	got := node(t, a)
	if got.State != StateActive || got.Mode != ModeReceive || got.Screen || got.Enabled || got.Grant.ID != key || !got.ExpiresAt.Equal(ends) {
		t.Fatalf("do outro lado: %+v", got)
	}
	b.settle(ctx) // ja entregue: nao pode acabar com o acordo
	if node(t, a).State != StateActive || node(t, b).State != StateActive {
		t.Fatal("o aviso repetido encerrou o acordo")
	}
	// Encurtar o prazo nunca o prolonga.
	if got, err := a.Adjust(ctx, pairID, Terms{Mode: ModeReceive, Minutes: 15}); err != nil || !got.ExpiresAt.Before(ends) {
		t.Fatalf("%+v %v", got, err)
	}
	time.Sleep(200 * time.Millisecond)
	// O outro no nao alarga nada com um aviso de reducao.
	e, _ := a.find(ctx, pairID)
	if _, err := a.receive(ctx, pa.pairing(), message{Action: "narrow", GrantID: e.grant.ID, Terms: Terms{Mode: ModeBoth, Screen: true}}); err == nil {
		t.Fatal("um aviso de reducao alargou o acordo")
	}
}

func TestMoreAccessNeedsTheOtherSide(t *testing.T) {
	ctx := context.Background()
	a, b, pa, _ := pair(t)
	agreed(t, a, b, Terms{Mode: ModeReceive, Minutes: 60})
	wider := Terms{Mode: ModeBoth, Minutes: 60, Screen: true}
	if _, err := a.Request(ctx, pairID, wider); err == nil {
		t.Fatal("um pedido normal nao troca um acordo ativo")
	}
	pa.offline.Store(true)
	if _, err := a.Adjust(ctx, pairID, wider); err == nil || node(t, a).State != StateActive || node(t, a).Screen {
		t.Fatalf("o pedido que nao chegou mexeu no acordo: %v", err)
	}
	pa.offline.Store(false)
	if _, err := a.Adjust(ctx, pairID, wider); err != nil {
		t.Fatal(err)
	}
	// O outro tem de confirmar; ate la vale o que ja estava.
	if mine, theirs := node(t, a), node(t, b); mine.Screen || mine.State != StateActive || mine.Sent == nil || theirs.Screen || theirs.Received == nil {
		t.Fatalf("%+v %+v", mine, theirs)
	}
	if _, err := b.Accept(ctx, pairID, wider); err != nil {
		t.Fatal(err)
	}
	if got := node(t, a); got.State != StateActive || got.Mode != ModeBoth || !got.Screen {
		t.Fatalf("%+v", got)
	}
}
