package folders

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func (n *node) state(t *testing.T) Folder {
	t.Helper()
	all, _, err := n.All(context.Background())
	if err != nil || len(all) != 1 {
		t.Fatal(all, err)
	}
	return all[0]
}

func active(t *testing.T) (a, b *node) {
	ctx := context.Background()
	a, b = nodes(t)
	if _, err := a.Offer(ctx, Folder{ID: shareID, PairingID: pairID, Name: "Fotos", Write: true, Minutes: 60}); err != nil {
		t.Fatal(err)
	}
	if got := b.state(t); got.State != StatePendingIn || got.Direction != In || !got.Write || got.Name != "Fotos" {
		t.Fatalf("%+v", got)
	}
	if _, err := b.Accept(ctx, shareID, true); err != nil {
		t.Fatal(err)
	}
	if f, g := a.state(t), b.state(t); f.State != StateActive || g.State != StateActive || !g.Linked || f.ExpiresAt == nil {
		t.Fatalf("%+v %+v", f, g)
	}
	return a, b
}

func open(t *testing.T, b *node) (io.ReadWriteCloser, string) {
	t.Helper()
	ticket, err := b.Connect(context.Background(), shareID)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := upgrade(b.web.URL + "/stream/" + ticket)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(conn, "ola")
	got := make([]byte, 3)
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "ola" {
		t.Fatal(string(got), err)
	}
	return conn, ticket
}

// closes mede quanto tempo a ligacao ainda dura.
func closes(t *testing.T, conn io.Reader) time.Duration {
	t.Helper()
	started, done := time.Now(), make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, conn); close(done) }()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("a ligação continuou aberta")
	}
	return time.Since(started)
}

func TestStreamsLiveWithTheShare(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, b := active(t)
	if _, err := b.Connect(ctx, shareID); StatusOf(err) != http.StatusServiceUnavailable {
		t.Fatalf("sem programa aberto: %v", err)
	}
	go a.program(ctx)
	time.Sleep(100 * time.Millisecond)
	conn, ticket := open(t, b)
	if _, err := upgrade(b.web.URL + "/stream/" + ticket); StatusOf(err) != http.StatusForbidden {
		t.Fatalf("o bilhete serviu duas vezes: %v", err)
	}
	if _, err := a.End(ctx, shareID); err != nil {
		t.Fatal(err)
	}
	if left := a.relay.Alive(shareID); left != 0 {
		t.Fatalf("revogada com %d ligacoes por cortar", left)
	}
	// Cortada antes de End responder; o fecho chega por TCP, onde repetir um segmento custa logo 200 ms.
	if took := closes(t, conn); took > 600*time.Millisecond {
		t.Fatalf("revogar demorou %v a cortar", took)
	}
	time.Sleep(200 * time.Millisecond)
	if got := b.state(t); got.State != StateEnded || got.Linked {
		t.Fatalf("o outro lado não soube: %+v", got)
	}
	if _, err := b.Connect(ctx, shareID); err == nil {
		t.Fatal("ligou depois de revogada")
	}
	if _, err := upgrade(a.web.URL + "/_bindnet/pairing/" + pairID + "/folder/" + shareID); StatusOf(err) != http.StatusGone {
		t.Fatal(err)
	}
}

func TestCutWhenItExpiresOrTheMediumCloses(t *testing.T) {
	for _, close := range []func(a *node){
		func(a *node) { a.blocked = true },
		func(a *node) { _, _ = a.db.Exec(`UPDATE mesh_folders SET expires_at = CURRENT_TIMESTAMP`) },
	} {
		ctx, cancel := context.WithCancel(context.Background())
		a, b := active(t)
		go a.program(ctx)
		time.Sleep(100 * time.Millisecond)
		conn, _ := open(t, b)
		close(a)
		closes(t, conn)
		cancel()
	}
}

func TestAgreementEdges(t *testing.T) {
	ctx := context.Background()
	a, b := active(t)
	other := b.pairing()
	other.ID = "99999999-2222-4333-8444-555555555555"
	for _, m := range []Message{{Action: "end", ShareID: shareID}, {Action: "offer", ShareID: shareID, Name: "x"}} {
		if err := a.Receive(ctx, other, m); err == nil {
			t.Fatalf("outro nó mexeu na partilha: %+v", m)
		}
	}
	for _, m := range []Message{{Action: "offer", ShareID: "../x", Name: "a"}, {Action: "offer", ShareID: strings.Repeat("a", 32), Name: "a\nb"},
		{Action: "offer", ShareID: strings.Repeat("a", 32), Name: strings.Repeat("é", 81)}, {Action: "offer", ShareID: strings.Repeat("a", 32), Name: "a", Minutes: -1},
		{Action: "accept", ShareID: shareID}, {Action: "x", ShareID: shareID}} {
		if err := b.Receive(ctx, b.pairing(), m); err == nil {
			t.Fatalf("aceitou %+v", m)
		}
	}
	// O outro desligado: acaba ja deste lado e o aviso segue quando ele voltar.
	a.offline = true
	if _, err := a.End(ctx, shareID); err != nil || a.state(t).State != StateEnded || b.state(t).State != StateActive {
		t.Fatal(err)
	}
	a.offline = false
	for range 30 {
		if time.Sleep(100 * time.Millisecond); b.state(t).State == StateEnded {
			return
		}
	}
	t.Fatal("o aviso não foi repetido")
}
