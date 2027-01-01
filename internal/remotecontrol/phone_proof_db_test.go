package remotecontrol

import (
	"context"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/proof"
	"bindnet/backend/internal/remotecontrol/users"
)

func TestPasswordOpensTheExternalDisplayToo(t *testing.T) {
	a, b, _, _ := pair(t)
	ctx := context.Background()
	project := Terms{Mode: ModeSend, Minutes: 60}
	if _, err := b.SetPassword(ctx, pairID, "senha-certa-1", false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Displays().Request(ctx, pairID, project, "senha-errada"); err == nil || node(t, b.Displays()).State != StateNone {
		t.Fatalf("senha errada: %v", err)
	}
	// Ver o ecra de la exige uma senha que o inclua; projetar nele, nao.
	if _, err := a.Displays().Request(ctx, pairID, Terms{Mode: ModeReceive, Minutes: 60}, "senha-certa-1"); err == nil {
		t.Fatal("viu o ecra com uma senha que nao o inclui")
	}
	if _, err := a.Displays().Request(ctx, pairID, project, "senha-certa-1"); err != nil {
		t.Fatal(err)
	}
	if mine, theirs := node(t, a.Displays()), node(t, b.Displays()); mine.State != StateActive || theirs.State != StateActive || theirs.Mode != ModeReceive {
		t.Fatalf("%+v %+v", mine, theirs)
	}
	if node(t, b).State != StateNone {
		t.Fatal("projetar nao da o controle")
	}
	// Os erros contam-se em conjunto: mudar de sessao nao da mais tentativas.
	for i := range users.MaxFailures {
		s := []*Service{a, a.Displays()}[i%2]
		_, _ = s.End(ctx, pairID)
		_, _ = s.Request(ctx, pairID, project, "senha-errada")
	}
	if _, err := a.Request(ctx, pairID, project, "senha-certa-1"); err == nil {
		t.Fatal("devia estar bloqueado")
	}
}

func TestAPhoneGetsTheProofAndNeverThePassword(t *testing.T) {
	a, _, peers, _ := pair(t)
	peers.mobile = true
	ctx := context.Background()
	for _, s := range []*Service{a, a.Displays()} {
		if _, err := s.Request(ctx, pairID, Terms{Mode: ModeSend, Minutes: 60}, "senha-certa-1"); err != nil {
			t.Fatal(err)
		}
		asked := node(t, s)
		want, _ := proof.Of(proof.Key("senha-certa-1", pairID), strings.Repeat("ab", 32), asked.Grant.ID)
		if asked.State != StatePendingOut || s.offered(pairID, asked.Grant.ID).proof != want || s.offered(pairID, "outro").proof != "" {
			t.Fatalf("%s: %+v", s.kind.label, asked)
		}
		if _, err := s.receive(ctx, pairing.Pairing{ID: pairID}, message{Action: "accept", GrantID: asked.Grant.ID, Terms: asked.Terms.reversed()}); err != nil || node(t, s).State != StateActive {
			t.Fatal("o celular aceitou e nao valeu", err)
		}
		// O pedido seguinte, sem senha, nao leva a prova do anterior.
		_, _ = s.End(ctx, pairID)
		if _, err := s.Request(ctx, pairID, Terms{Mode: ModeSend, Minutes: 60}); err != nil || s.offered(pairID, node(t, s).Grant.ID).proof != "" {
			t.Fatal("prova a mais", err)
		}
	}
}
