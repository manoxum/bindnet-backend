package remotecontrol

import (
	"context"
	"testing"
	"time"
)

// Com a senha abre-se uma sessao so: os dois tipos, e encerrar de qualquer lado acaba os dois.
func TestPasswordOpensBothAndEndingClosesBoth(t *testing.T) {
	ctx := context.Background()
	a, b, _, _ := pair(t)
	if _, err := b.SetPassword(ctx, pairID, "senha-da-sessao", true); err != nil {
		t.Fatal(err)
	}
	for _, from := range []*Service{a, a.Displays()} {
		if _, err := from.Enter(ctx, pairID, Terms{Mode: ModeSend, Screen: true}, "senha-da-sessao"); err != nil {
			t.Fatal(err)
		}
		for _, one := range []*Service{a, b, a.Displays(), b.Displays()} {
			if got := node(t, one); got.State != StateActive {
				t.Fatalf("%s: %+v", one.kind.label, got)
			}
		}
		// Encerra quem la esta; o aviso segue para o outro pelos dois tipos.
		if _, err := b.Leave(ctx, pairID); err != nil {
			t.Fatal(err)
		}
		for _, one := range []*Service{a, b, a.Displays(), b.Displays()} {
			waitFor(t, func() bool { return node(t, one).State == StateEnded })
		}
	}
}

// Sem credencial nada se abre por arrasto, e recusar um pedido nao recusa o outro.
func TestAskingStaysSeparate(t *testing.T) {
	ctx := context.Background()
	a, b, _, _ := pair(t)
	if _, err := a.Enter(ctx, pairID, Terms{Mode: ModeSend, Screen: true}, ""); err != nil {
		t.Fatal(err)
	}
	if got := node(t, b.Displays()); got.State != StateNone {
		t.Fatalf("pediu o que ninguem escolheu: %+v", got)
	}
	if _, err := a.Displays().Enter(ctx, pairID, Terms{Mode: ModeSend}, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Displays().Leave(ctx, pairID); err != nil {
		t.Fatal(err)
	}
	if got := node(t, b); got.State != StatePendingIn {
		t.Fatalf("recusar o ecra levou o controlo: %+v", got)
	}
}

// Uma senha sem ecra nao passa a mostrar o ecra de la: o outro tipo so o deixa receber o daqui,
// que a mesma senha ja permitia sozinha.
func TestPasswordWithoutScreenNeverShowsTheirs(t *testing.T) {
	ctx := context.Background()
	a, b, _, _ := pair(t)
	if _, err := b.SetPassword(ctx, pairID, "senha-sem-ecra", false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Enter(ctx, pairID, Terms{Mode: ModeSend, Screen: true}, "senha-sem-ecra"); err != nil {
		t.Fatal(err)
	}
	if got := node(t, b); got.State != StateActive || got.Screen {
		t.Fatalf("controlo: %+v", got)
	}
	if got := node(t, b.Displays()); got.State == StateActive && got.Mode != ModeReceive {
		t.Fatalf("a senha sem ecrã não pode mostrar o ecrã de lá: %+v", got)
	}
}

// O aviso de fim segue a parte.
func waitFor(t *testing.T, done func() bool) {
	t.Helper()
	for deadline := time.Now().Add(3 * time.Second); !done(); {
		if time.Now().After(deadline) {
			t.Fatal("o outro lado não soube do fim")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
