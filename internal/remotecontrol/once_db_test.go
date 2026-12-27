package remotecontrol

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func says(s *Service, at time.Time, state string) {
	s.watchUse(json.RawMessage(`{"nodes":{"`+pairID+`":`+state+`}}`), at)
}

func step(t *testing.T, s *Service, at time.Time) Node {
	t.Helper()
	entries, err := s.load(context.Background())
	if err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	s.settleOnce(context.Background(), entries[0], at)
	return node(t, s)
}

func once(t *testing.T, a, b *Service) {
	t.Helper()
	ctx := context.Background()
	if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend, Minutes: onceMinutes}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Accept(ctx, pairID, Terms{Mode: ModeReceive}); err == nil {
		t.Fatal("quem recebeu um pedido para uma sessão não o pode alargar")
	}
	if _, err := b.Accept(ctx, pairID, Terms{Mode: ModeReceive, Minutes: onceMinutes}); err != nil {
		t.Fatal(err)
	}
}

// Uma so sessao: ligado sem usar nao a gasta; uma falha curta nao a acaba.
func TestSingleSessionEndsWithTheSession(t *testing.T) {
	a, b, _, _ := pair(t)
	once(t, a, b)
	at := time.Now()
	says(a, at, `{"connected":true}`)
	if got := step(t, a, at.Add(time.Hour)); got.State != StateActive || got.StartedAt != nil {
		t.Fatalf("ainda não se usou: %+v", got)
	}
	says(a, at, `{"connected":true,"controlling":true}`)
	if got := step(t, a, at); got.StartedAt == nil {
		t.Fatal("a sessão devia ter começado")
	}
	says(a, at.Add(50*time.Second), `{"connected":true}`)
	says(a, at.Add(90*time.Second), `{"connected":false}`)
	if got := step(t, a, at.Add(100*time.Second)); got.State != StateActive {
		t.Fatal("uma falha de 50 s não acaba a sessão")
	}
	if got := step(t, a, at.Add(111*time.Second)); got.State != StateEnded {
		t.Fatalf("a sessão acabou: %+v", got)
	}
	if mine, _ := a.AgentNodes(context.Background()); len(mine) != 0 {
		t.Fatal("o agente ainda recebe o nó")
	}
	if _, err := a.SetLayout(context.Background(), pairID, Layout{Enabled: true, Side: "right"}); err == nil {
		t.Fatal("não se pode voltar a iniciar")
	}
	// Um acordo novo comeca por usar.
	once(t, a, b)
	if got := step(t, a, at.Add(time.Hour)); got.State != StateActive || got.StartedAt != nil {
		t.Fatalf("o uso anterior gastou o novo: %+v", got)
	}
}

func TestStoppingEndsTheSingleSession(t *testing.T) {
	a, b, _, _ := pair(t)
	once(t, a, b)
	at := time.Now()
	says(a, at, `{"connected":true,"controlling":true}`)
	started := step(t, a, at)
	layout := started.Layout
	layout.Enabled = false
	if got, err := a.SetLayout(context.Background(), pairID, layout); err != nil || got.State != StateEnded {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestSingleProjection(t *testing.T) {
	a, b, _, _ := pair(t)
	once(t, a.Displays(), b.Displays())
	at := time.Now()
	says(a, at, `{"connected":true,"controlling":true}`)
	if got := step(t, a.Displays(), at); got.StartedAt != nil {
		t.Fatal("controlar não gasta a sessão de ecrã externo")
	}
	says(a, at, `{"connected":true,"projecting":true}`)
	if got := step(t, a.Displays(), at); got.StartedAt == nil {
		t.Fatal("a projeção devia ter começado")
	}
	// Continua ligado, mas deixou de projetar.
	says(a, at.Add(70*time.Second), `{"connected":true}`)
	if got := step(t, a.Displays(), at.Add(70*time.Second)); got.State != StateEnded {
		t.Fatalf("%+v", got)
	}
}

// O celular ve o pedido quando pergunta e so vale depois de a pessoa confirmar.
func TestPhoneConfirmsEachSession(t *testing.T) {
	ctx := context.Background()
	a, _, pa, _ := pair(t)
	pa.mobile = true
	for _, s := range []*Service{a, a.Displays()} {
		if got, err := s.Request(ctx, pairID, Terms{Mode: ModeSend, Minutes: 60}); err != nil || got.State != StatePendingOut {
			t.Fatalf("%+v %v", got, err)
		}
		e, _ := s.find(ctx, pairID)
		view := phoneViewOf(e)
		if view.State != StatePendingIn || view.Mode != ModeReceive {
			t.Fatalf("o celular vê: %+v", view)
		}
		answer := message{Action: "accept", GrantID: view.GrantID, Terms: view.Terms}
		answer.Minutes = onceMinutes
		if _, err := s.receive(ctx, e.pairing, answer); err != nil {
			t.Fatal(err)
		}
		if got := node(t, s); got.State != StateActive || got.Minutes != onceMinutes || got.ExpiresAt != nil {
			t.Fatalf("aceite só para uma sessão: %+v", got)
		}
	}
	if _, err := a.End(ctx, pairID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend}); err != nil {
		t.Fatal(err)
	}
	e, _ := a.find(ctx, pairID)
	if _, err := a.receive(ctx, e.pairing, message{Action: "end", GrantID: e.grant.ID}); err != nil {
		t.Fatal(err)
	}
	if got := node(t, a); got.State != StateDeclined {
		t.Fatalf("recusado no celular: %+v", got)
	}
}
