package remotecontrol

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/remotecontrol/proof"
)

// O PIN abre so perto e o acordo fica fora da internet; a senha abre de longe.
func TestPINOnlyOpensNearby(t *testing.T) {
	ctx := context.Background()
	a, b, pa, _ := pair(t)
	for _, wrong := range []string{"123", "12a4", "1234567890123"} {
		if _, err := b.SavePassword(ctx, "", PasswordInput{Name: "casa", PIN: wrong, Nodes: []string{pairID}}); err == nil {
			t.Fatalf("aceitou o PIN %q", wrong)
		}
	}
	saved, err := b.SavePassword(ctx, "", PasswordInput{Name: "casa", PIN: "482913", Screen: true, Nodes: []string{pairID}})
	if err != nil || !saved.HasPIN || saved.HasPassword {
		t.Fatalf("%+v %v", saved, err)
	}
	control := Terms{Mode: ModeSend, Screen: true}
	if _, err := a.Request(ctx, pairID, control, "482913"); err == nil || node(t, b).State == StateActive {
		t.Fatal("o PIN abriu de longe")
	}
	pa.near = true
	if _, err := a.Request(ctx, pairID, control, "482913"); err != nil {
		t.Fatal(err)
	}
	for _, s := range []*Service{a, b} {
		if got := node(t, s); got.State != StateActive || !got.Near {
			t.Fatalf("%+v", got)
		}
		nodes, _ := s.AgentNodes(ctx)
		if len(nodes) != 1 || slices.Contains(nodes[0].ControlMedia, media.P2P) || slices.Contains(nodes[0].ControlMedia, media.Gateway) || len(nodes[0].ControlMedia) == 0 {
			t.Fatalf("o acordo do PIN saiu para a internet: %+v", nodes)
		}
	}
	// Junta-se a senha sem voltar a escrever o PIN, e entra-se de novo, agora de fora.
	saved, err = b.SavePassword(ctx, saved.ID, PasswordInput{Name: "casa", Password: "senha-de-fora", Screen: true, Nodes: []string{pairID}})
	if err != nil || !saved.HasPIN || !saved.HasPassword {
		t.Fatalf("%+v %v", saved, err)
	}
	pa.near = false
	if _, err := a.Adjust(ctx, pairID, node(t, a).Terms, "senha-de-fora"); err != nil {
		t.Fatal(err)
	}
	if mine, theirs := node(t, a), node(t, b); mine.State != StateActive || mine.Near || theirs.State != StateActive || theirs.Near || !theirs.PasswordPIN {
		t.Fatalf("%+v %+v", mine, theirs)
	}
}

func TestNearbyNeverMeansEverything(t *testing.T) {
	if got := nearby([]string{media.Gateway, media.P2P}); len(got) != 1 || got[0] != "" {
		t.Fatalf("lista vazia contava como todos: %v", got)
	}
	if got := nearby([]string{media.USB, media.P2P}); !slices.Equal(got, []string{media.USB}) {
		t.Fatal(got)
	}
}

type arriving struct {
	medium string
	inside bool
}

func (a arriving) RequestMedium(context.Context, *http.Request, pairing.Pairing) string {
	return a.medium
}
func (a arriving) Tunnelled(*http.Request) bool { return a.inside }

// Um fio que este no abriu para fora traz o endereco dele proprio, e nao prova que o outro
// esteja em casa.
func TestATunnelIsNeverNear(t *testing.T) {
	for _, c := range []struct {
		source string
		how    arriving
		near   bool
	}{
		{"192.168.1.9", arriving{medium: media.Network}, true}, {"192.168.1.9", arriving{medium: media.Network, inside: true}, false},
		{"203.0.113.7", arriving{medium: media.Network}, false}, {"192.168.1.9", arriving{medium: media.Gateway}, false},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.Header.Set("X-Bindnet-Channel", "direct")
		r.Header.Set("X-Forwarded-For", c.source)
		if arrivedNear(context.Background(), r, pairing.Pairing{}, c.how) != c.near {
			t.Errorf("%+v", c)
		}
	}
}

// Uma sessao trancada so abre com a prova feita com a chave do acordo, com o PIN so de perto.
func TestUnlockLockedSession(t *testing.T) {
	a, b, pa, _ := pair(t)
	ctx := context.Background()
	if _, err := b.SetPassword(ctx, pairID, "Senha-forte-42!", true); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Request(ctx, pairID, Terms{Mode: ModeSend, Screen: true}, "Senha-forte-42!"); err != nil {
		t.Fatal(err)
	}
	host, entry := restoreHost{s: b}, "0123456789abcdef0123456789abcdef"
	e, err := b.find(ctx, pairID)
	if err != nil {
		t.Fatal(err)
	}
	key := controlKey(pa.pairing().SharedKey, e.grant.ID)
	for password, want := range map[string]int{"errada-Senha-1!": http.StatusForbidden, "Senha-forte-42!": http.StatusOK} {
		given, err := proof.Of(proof.Key(password, pairID), key, entry)
		if err != nil {
			t.Fatal(err)
		}
		if status, _ := host.Unlock(ctx, pairID, entry, given, false); status != want {
			t.Fatal(password, status)
		}
	}
}
