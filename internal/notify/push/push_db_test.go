package push

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/notify"
	"bindnet/backend/internal/notify/push/pushtest"
)

func (f *fixture) next() pushtest.Message {
	f.t.Helper()
	select {
	case m := <-f.browser.Messages:
		return m
	case <-time.After(5 * time.Second):
		f.t.Fatal("o aviso nao chegou")
		return pushtest.Message{}
	}
}

func TestPublishReachesTheChosenDevices(t *testing.T) {
	f := setup(t)
	f.subscribe("a", `"files","pairing"`)
	f.subscribe("b", `"pairing"`)
	notify.OnPublish(f.service.Enqueue)
	defer notify.OnPublish(func(notify.Item) {})
	go f.service.Run(t.Context())

	notify.Publish(t.Context(), f.db, "files", "📤 «segredo.pdf» descarregado", "Por 10.0.0.9", "/files#send", false)
	got := f.next()
	var msg message
	if err := json.Unmarshal(got.Body, &msg); err != nil || got.Path != "/a" || msg.Title != "Ficheiro descarregado" || msg.Link != "/files#send" || msg.ID == 0 || strings.Contains(string(got.Body), "segredo") {
		t.Fatalf("chegou %s a %s (%v)", got.Body, got.Path, err)
	}
	notify.Publish(t.Context(), f.db, "pairing", "🤝 Pedido de emparelhamento", "", "/bindnets", false)
	if paths := f.next().Path + f.next().Path; paths != "/a/b" && paths != "/b/a" {
		t.Fatalf("chegou a %s", paths)
	}
	if w := f.call("b", "POST", "/api/push/test", ""); w.Code != http.StatusNoContent || f.next().Path != "/b" {
		t.Fatalf("teste: %d %s", w.Code, w.Body)
	}
}

func TestSubscriptionEndsWithTheSession(t *testing.T) {
	f := setup(t)
	f.subscribe("a", `"system"`)
	f.subscribe("b", `"system"`)
	if w := f.call("a", "POST", "/api/auth/logout", ""); w.Code != http.StatusNoContent || f.count() != 1 {
		t.Fatalf("sair: %d, ficaram %d", w.Code, f.count())
	}
	// Mudar a senha muda o segredo: nenhuma sessao antiga recebe mais nada.
	f.admin.SecretHex = "012345"
	rows, _ := list(t.Context(), f.db)
	if err := f.service.send(t.Context(), rows[0], []byte("{}"), time.Minute, false); err == nil || f.browser.Hits() != 0 || f.count() != 0 {
		t.Fatalf("enviou a uma sessao que ja nao vale: %v", err)
	}
}

func TestGoneAndRetries(t *testing.T) {
	f := setup(t)
	f.subscribe("a", `"system"`)
	f.browser.Answer(http.StatusServiceUnavailable, nil)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go f.service.Run(ctx)
	f.service.Enqueue(notify.Item{Kind: "system", Title: "x", CreatedAt: time.Now()})
	f.wait(func() bool { return f.browser.Hits() == 3 && f.service.pending.Load() == 0 })
	time.Sleep(50 * time.Millisecond)
	if f.browser.Hits() != 3 || f.count() != 1 {
		t.Fatalf("tentou %d vezes", f.browser.Hits())
	}
	f.service.Enqueue(notify.Item{Kind: "system", Title: "x", CreatedAt: time.Now().Add(-2 * usefulFor)})
	f.browser.Answer(http.StatusGone, nil)
	f.service.Enqueue(notify.Item{Kind: "system", Title: "x", CreatedAt: time.Now()})
	f.wait(func() bool { return f.count() == 0 })
	if f.browser.Hits() != 4 {
		t.Fatal("um aviso fora de prazo nao se envia")
	}
}

func (f *fixture) wait(done func() bool) {
	f.t.Helper()
	for range 250 {
		if done() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	f.t.Fatal("nao aconteceu a tempo")
}

func TestRoutesGuard(t *testing.T) {
	f := setup(t)
	if f.call("", "GET", "/api/push", "").Code != http.StatusUnauthorized || f.call("", "PUT", "/api/push/subscription", "{}").Code != http.StatusUnauthorized {
		t.Fatal("exige sessao")
	}
	for _, body := range []string{"", "{", "[]", `{"endpoint":"https://push.example.com/x"}`, f.subscription("https://10.0.0.1/x", ""), f.subscription("http://push.example.com/x", ""),
		f.subscription("https://push.example.com/x", `,"kinds":["outra"]`), `{"endpoint":"` + strings.Repeat("a", maxBody) + `"}`} {
		if w := f.call("a", "PUT", "/api/push/subscription", body); w.Code != http.StatusBadRequest {
			t.Errorf("%.80s: %d", body, w.Code)
		}
	}
	if w := f.call("a", "PUT", "/api/push/subscription", f.subscription("https://push.example.com/x", "")); w.Code != http.StatusConflict {
		t.Fatalf("renovar sem haver inscricao: %d", w.Code)
	}
	for i := range maxPerUser {
		f.subscribe(fmt.Sprint("s", i), `"system"`)
	}
	if w := f.call("mais", "PUT", "/api/push/subscription", f.subscription("https://push.example.com/mais", `,"kinds":[]`)); w.Code != http.StatusConflict {
		t.Fatalf("limite: %d", w.Code)
	}
	if w := f.call("s0", "PUT", "/api/push/subscription", f.subscription("https://push.example.com/novo", "")); w.Code != http.StatusNoContent || f.count() != maxPerUser {
		t.Fatalf("renovar o endereco: %d", w.Code)
	}
	shown := f.call("s0", "GET", "/api/push", "").Body.String()
	if strings.Contains(shown, "push.example.com") || strings.Contains(shown, "s1.") || !strings.Contains(shown, `"kinds":["system"],"current":true`) {
		t.Fatalf("lista: %s", shown)
	}
	rows, _ := list(t.Context(), f.db)
	if f.call("s0", "DELETE", fmt.Sprint("/api/push/subscriptions/", rows[0].id), "").Code != http.StatusNoContent || f.count() != maxPerUser-1 {
		t.Fatal("retirar da lista")
	}
}

func TestEnqueueNeverBlocks(t *testing.T) {
	s := &Service{events: make(chan notify.Item, eventQueue)}
	start := time.Now()
	for range eventQueue * 4 {
		s.Enqueue(notify.Item{})
	}
	if time.Since(start) > time.Second {
		t.Fatal("a fila cheia atrasou quem publica")
	}
}
