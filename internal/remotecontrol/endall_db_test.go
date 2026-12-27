package remotecontrol

import (
	"context"
	"testing"
	"time"
)

func agree(t *testing.T, from, to *Service, mode string) {
	t.Helper()
	terms := Terms{Mode: mode, Screen: true}
	if _, err := from.Request(context.Background(), pairID, terms); err != nil {
		t.Fatal(err)
	}
	if _, err := to.Accept(context.Background(), pairID, terms.reversed()); err != nil {
		t.Fatal(err)
	}
}

// Com o outro no desligado: tudo acaba aqui na hora, ninguem volta a entrar com a
// senha, e o aviso chega quando ele aparecer.
func TestEndAllWithTheOtherNodeGone(t *testing.T) {
	ctx := context.Background()
	a, b, pa, pb := pair(t)
	cleanHistory(t, pa, pb)
	agree(t, a, b, ModeBoth)
	agree(t, a.Displays(), b.Displays(), ModeSend)
	if _, err := a.SetPassword(ctx, pairID, "senha-do-dono", true); err != nil {
		t.Fatal(err)
	}
	controlled(a, time.Now(), seen)
	pa.offline.Store(true)

	started := time.Now()
	ended, err := a.EndAll(ctx)
	if err != nil || ended.Sessions != 2 || ended.Passwords != 1 || len(ended.Nodes) != 1 {
		t.Fatalf("%+v %v", ended, err)
	}
	if took := time.Since(started); took > 2*time.Second {
		t.Fatalf("esperou pelo outro nó: %v", took)
	}
	if mine, _ := a.AgentNodes(ctx); len(mine) != 0 {
		t.Fatalf("o agente ainda recebe chaves: %+v", mine)
	}
	if got := page(t, a.History(), time.Now()); len(got.Live) != 0 || len(got.Sessions) != 1 || got.Sessions[0].Approximate {
		t.Fatalf("%+v", got)
	}
	// O outro ainda julga que tem acordo; mesmo sem ele, a senha ja nao abre.
	if node(t, b).State != StateActive {
		t.Fatal("o outro lado nao podia saber")
	}
	if _, err := b.End(ctx, pairID); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Request(ctx, pairID, Terms{Mode: ModeSend}, "senha-do-dono"); err == nil {
		t.Fatal("voltou a ligar sozinho com a senha")
	}
	if node(t, a).State == StateActive {
		t.Fatal("ficou ativo")
	}
	// Quando ele volta, o ciclo entrega o aviso que faltava.
	pa.offline.Store(false)
	a.Displays().settle(ctx)
	if got := node(t, b.Displays()); got.State != StateEnded {
		t.Fatalf("o aviso não chegou: %+v", got)
	}
}

func TestEndAllCancelsWhatWasOnlyAsked(t *testing.T) {
	ctx := context.Background()
	a, b, _, _ := pair(t)
	if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Displays().Request(ctx, pairID, Terms{Mode: ModeSend}); err != nil {
		t.Fatal(err)
	}
	pending := node(t, a)
	ended, err := a.EndAll(ctx)
	if err != nil || ended.Sessions != 0 || ended.Requests != 2 {
		t.Fatalf("%+v %v", ended, err)
	}
	// Uma aceitacao que ja vinha a caminho nao a reabre.
	e, _ := a.find(ctx, pairID)
	if _, err := a.receive(ctx, e.pairing, message{Action: "accept", GrantID: e.grant.ID, Terms: pending.Terms.reversed()}); err == nil {
		t.Fatal("a aceitação tardia valeu")
	}
	if again, err := a.EndAll(ctx); err != nil || again.Sessions+again.Requests != 0 {
		t.Fatalf("%+v %v", again, err)
	}
}
