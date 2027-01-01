package nat

import (
	"context"
	"net/http"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"
)

func until(t *testing.T, failure string, ready func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ready(); time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal(failure)
		}
	}
}

func state(t *testing.T, s *side, id string) model.Pairing {
	p, err := store.Get(context.Background(), s.Node.DB, id)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// terms: cada um oferece o seu servico e quer o do outro.
func terms(name string) model.Terms {
	return model.Terms{OfferEnabled: true, OfferServices: []string{name}, Consume: true}
}

// ask pede host ao no de p pelos caminhos verdadeiros.
func ask(t *testing.T, s *side, p model.Pairing, host string) int {
	t.Helper()
	request, _ := http.NewRequestWithContext(t.Context(), "GET", "https://x/", nil)
	response, err := s.Node.Carry(p, host, request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	return response.StatusCode
}

// agree emparelha os dois: from pede a address, to aceita e as duas pessoas confirmam.
func agree(t *testing.T, from, to *side, address, offered, wanted string) string {
	t.Helper()
	ctx := context.Background()
	issued, err := from.Actions.Issue(ctx, address, nil, terms(offered))
	if err != nil {
		t.Fatal(err)
	}
	until(t, "nao ha por onde responder ao pedido", func() bool { return len(to.Node.Ways.Channels(state(t, to, issued.ID))) > 0 })
	until(t, "a aceitacao nao chegou", func() bool {
		_, err := to.Actions.Accept(ctx, issued.ID, terms(wanted))
		return err == nil
	})
	mine, theirs := state(t, from, issued.ID), state(t, to, issued.ID)
	if mine.State != model.StateConfirming || mine.Handshake.Code == "" || mine.Handshake.Code != theirs.Handshake.Code {
		t.Fatalf("%s e %s", mine.State, theirs.State)
	}
	from.Reconciler.SyncOnce(ctx)
	to.Reconciler.SyncOnce(ctx)
	for _, one := range []*side{from, to} {
		if _, err := one.Actions.Confirm(ctx, issued.ID); err != nil {
			t.Fatal(err)
		}
	}
	if mine, theirs = state(t, from, issued.ID), state(t, to, issued.ID); mine.State != model.StateActive || theirs.State != model.StateActive {
		t.Fatalf("%s e %s", mine.State, theirs.State)
	}
	return issued.ID
}

func pairOver(t *testing.T, a, b *side, id string) {
	t.Helper()
	ctx := context.Background()
	if a.Meet.Up(id) || b.Meet.Up(id) {
		t.Fatal("ligou-se antes de as pessoas confirmarem")
	}
	if _, err := b.Actions.Accept(ctx, id, terms("app.b.bnet.com")); err != nil {
		t.Fatal(err)
	}
	until(t, "a nao soube da aceitacao", func() bool { return state(t, a, id).State == model.StateConfirming })
	if code := state(t, a, id).Handshake.Code; code == "" || code != state(t, b, id).Handshake.Code {
		t.Fatal("codigos diferentes")
	}
	for _, s := range []*side{a, b} {
		if _, err := s.Actions.Confirm(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	linked(t, a, b, id)
}

func linked(t *testing.T, a, b *side, id string) {
	t.Helper()
	ctx := context.Background()
	until(t, "a ligacao direta nao ficou pronta", func() bool { return a.Meet.Up(id) && b.Meet.Up(id) })
	pa, pb := state(t, a, id), state(t, b, id)
	if status := ask(t, a, pa, "app.b.bnet.com"); status != http.StatusOK || b.medium != media.P2P {
		t.Fatal("a nao usa o servico de b", status, b.medium)
	}
	if status := ask(t, b, pb, "flowcore.a.bnet.com"); status != http.StatusOK || a.medium != media.P2P {
		t.Fatal("b nao usa o servico de a", status, a.medium)
	}
	if status := ask(t, a, pa, "outro.b.bnet.com"); status != http.StatusForbidden {
		t.Fatal("a usou um servico que b nao ofereceu", status)
	}
	a.Reconciler.SyncOnce(ctx)
	b.Reconciler.SyncOnce(ctx)
	if failed := state(t, a, id).LastError + state(t, b, id).LastError; failed != "" {
		t.Fatal(failed)
	}
}

// own e o unico servico que s expoe.
func own(t *testing.T, s *side) (name string) {
	t.Helper()
	if err := s.Node.DB.QueryRow(`SELECT fqdn FROM mesh_exposures`).Scan(&name); err != nil {
		t.Fatal(err)
	}
	return name
}

func confirm(t *testing.T, asks, gets *side, id string) {
	t.Helper()
	ctx := context.Background()
	if _, err := gets.Actions.Accept(ctx, id, terms(own(t, gets))); err != nil {
		t.Fatal(err)
	}
	until(t, "a aceitacao nao chegou", func() bool { return state(t, asks, id).State == model.StateConfirming })
	for _, s := range []*side{asks, gets} {
		if _, err := s.Actions.Confirm(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
}
