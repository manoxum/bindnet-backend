package remotecontrol

import (
	"context"
	"encoding/json"
	"testing"

	"bindnet/backend/internal/remotecontrol/crowd"
)

func TestViewOnlySurvivesAPasswordButNotAHandshake(t *testing.T) {
	ctx := context.Background()
	a, b, _, _ := pair(t)
	ask := func(password string) {
		t.Helper()
		if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend, Screen: true}, password); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := b.SetPassword(ctx, pairID, "senha de teste", true); err != nil {
		t.Fatal(err)
	}
	ask("senha de teste")
	if limited, err := b.SetViewOnly(ctx, pairID, true); err != nil || limited.State != StateActive || !limited.ViewOnly {
		t.Fatalf("a sessao devia continuar, so a ver: %+v %v", limited, err)
	}
	nodes, err := b.AgentNodes(ctx)
	if err != nil || len(nodes) != 1 {
		t.Fatal(nodes, err)
	}
	if raw, _ := json.Marshal(nodes[0]); !json.Valid(raw) || !nodes[0].ViewOnly {
		t.Error("o agente nao ficou a saber")
	}
	// Quem foi limitado acaba a sessao e pede outra com a senha: continua limitado.
	if _, err := a.End(ctx, pairID); err != nil {
		t.Fatal(err)
	}
	ask("senha de teste")
	if again := node(t, b); again.State != StateActive || !again.ViewOnly {
		t.Fatalf("a senha devolveu-lhe o rato: %+v", again)
	}
	if _, err := a.End(ctx, pairID); err != nil {
		t.Fatal(err)
	}
	ask("")
	if accepted, err := b.Accept(ctx, pairID, Terms{Mode: ModeReceive, Screen: true}); err != nil || accepted.ViewOnly {
		t.Fatalf("aceite a mao, controla: %+v %v", accepted, err)
	}
}

func TestGuestLimitReachesTheAgent(t *testing.T) {
	ctx := context.Background()
	a, _, pa, _ := pair(t)
	read := func() (tag string, most int) {
		t.Helper()
		body, err := a.WaitAgentNodes(ctx, "")
		var answer struct {
			Tag       string `json:"tag"`
			MaxGuests int    `json:"maxGuests"`
		}
		if err != nil || json.Unmarshal(body, &answer) != nil {
			t.Fatal(string(body), err)
		}
		return answer.Tag, answer.MaxGuests
	}
	if _, err := pa.db.Exec(`DELETE FROM panel_config WHERE key = 'remote_control_max_guests'`); err != nil {
		t.Fatal(err)
	}
	before, most := read()
	if most != crowd.Default {
		t.Errorf("por omissao %d", most)
	}
	if err := crowd.SetLimit(ctx, pa.db, 33); err == nil {
		t.Error("aceitou um limite sem sentido")
	}
	if err := crowd.SetLimit(ctx, pa.db, 2); err != nil {
		t.Fatal(err)
	}
	if after, most := read(); most != 2 || after == before {
		t.Errorf("o agente nao soube do limite novo: %d", most)
	}
}
