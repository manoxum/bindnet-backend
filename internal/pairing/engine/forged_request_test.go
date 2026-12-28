package engine

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/pairtest"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/store"
)

// Um pedido recebido traz o fingerprint que quiser: em nome de B, nao pode
// apagar o pedido que A enviou a B e ainda espera resposta.
func TestIncomingRequestKeepsTheOneSent(t *testing.T) {
	dsnA, dsnB := os.Getenv("BINDNET_TEST_DATABASE_URL_A"), os.Getenv("BINDNET_TEST_DATABASE_URL_B")
	if dsnA == "" || dsnB == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A/_B nao definidos")
	}
	netaddr.IsHostOwn = func(net.IP) bool { return false }
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
	ctx := context.Background()
	a, serverA := testNode(t, dsnA, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "flowcore.a.bnet.com")
	b, serverB := testNode(t, dsnB, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "app.b.bnet.com")
	facing(a, serverB)
	facing(b, serverA)
	terms := model.Terms{Consume: true}
	sent, err := a.Actions.Issue(ctx, "127.0.0.1:8531", nil, terms)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.Node.DB.Exec(`DELETE FROM mesh_pairings`); err != nil {
		t.Fatal(err)
	}
	other, err := b.Actions.Issue(ctx, "127.0.0.1:8531", nil, terms)
	if err != nil {
		t.Fatal(err)
	}
	if p, err := store.Get(ctx, a.Node.DB, sent.ID); err != nil || p.State != model.StatePendingOut {
		t.Fatalf("o pedido enviado desapareceu: %v %v", p.State, err)
	}
	if p, err := store.Get(ctx, a.Node.DB, other.ID); err != nil || p.State != model.StatePendingIn {
		t.Fatalf("o pedido recebido nao ficou: %v %v", p.State, err)
	}
}

// waitForChange poe o celular a espera de que mude o que pode usar; a funcao
// devolvida confere que o soube em menos de 2 s.
func waitForChange(t *testing.T, mux *http.ServeMux, phone *pairtest.Phone) (check func()) {
	ask := func(mark string) string {
		var message protocol.WatchMessage
		w := phone.Call(mux, "POST", "/watch", protocol.WatchMessage{Mark: mark})
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &message) != nil {
			return ""
		}
		return message.Mark
	}
	mark := ask("")
	if mark == "" {
		t.Fatal("a primeira pergunta devia responder logo")
	}
	next, started := make(chan string, 1), time.Now()
	go func() { next <- ask(mark) }()
	return func() {
		select {
		case now := <-next:
			if now == "" || now == mark {
				t.Fatalf("o celular acordou sem mudança: %q", now)
			}
		case <-time.After(2*time.Second - time.Since(started)):
			t.Fatal("o celular não soube da revogação em 2 s")
		}
	}
}
