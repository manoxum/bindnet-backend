package phonenotices

import (
	"strings"
	"testing"
	"time"
)

func snapshot(rev string, notices ...Notice) Snapshot { return Snapshot{Rev: rev, Notices: notices} }

func TestPutBoundsAndCleansWhatThePhoneSends(t *testing.T) {
	store := NewStore()
	many := []Notice{
		{ID: "a", App: "Chat", Title: "x\u0007\u202ey", Text: strings.Repeat("é", 2000), Reply: true, Hidden: true},
		{ID: "a"}, {ID: "../b"},
	}
	for i := range 50 {
		many = append(many, Notice{ID: "n" + string(rune('A'+i%26)) + string(rune('a'+i/26))})
	}
	store.Put("p", "Telefone", snapshot("r1", many...))
	got := store.Views()[0].Notices
	if len(got) != maxNotices || got[0].Title != "xy" || len([]rune(got[0].Text)) != maxText || got[0].Reply {
		t.Fatalf("limites: %d %q %d %v", len(got), got[0].Title, len([]rune(got[0].Text)), got[0].Reply)
	}
}

func TestOrdersOnlyForLiveNoticesAndUntilAnswered(t *testing.T) {
	store := NewStore()
	store.Put("p", "Telefone", snapshot("r1", Notice{ID: "a", Reply: true}, Notice{ID: "b"}))
	for _, refused := range [][3]string{{"x", "reply", "oi"}, {"b", "reply", "oi"}, {"a", "reply", " "}, {"a", "dismiss", ""}, {"a", "run", "oi"}} {
		if _, err := store.Ask("p", refused[0], refused[1], refused[2]); err == nil {
			t.Fatalf("aceitou %v", refused)
		}
	}
	if _, err := store.Ask("outro", "a", "reply", "oi"); err == nil {
		t.Fatal("aceitou um celular sem avisos")
	}
	id, err := store.Ask("p", "a", "reply", "oi")
	if err != nil || !store.Hint("p").Pending {
		t.Fatalf("pedido: %v", err)
	}
	if orders := store.Put("p", "Telefone", snapshot("r2", Notice{ID: "a", Reply: true})); len(orders) != 1 || orders[0].Text != "oi" {
		t.Fatalf("por entregar: %v", orders)
	}
	done := snapshot("r3")
	done.Done = []Result{{ID: id, OK: true}}
	if orders := store.Put("p", "Telefone", done); len(orders) != 0 || store.Views()[0].Orders[0].State != Done {
		t.Fatalf("depois de cumprido: %v", orders)
	}
}

func TestOrdersExpireAndDisablingForgetsEverything(t *testing.T) {
	store, now := NewStore(), time.Now()
	store.now = func() time.Time { return now }
	store.Put("p", "Telefone", snapshot("r1", Notice{ID: "a", Dismiss: true}))
	if _, err := store.Ask("p", "a", "dismiss", ""); err != nil {
		t.Fatal(err)
	}
	now = now.Add(answerIn + time.Second)
	if store.Hint("p").Pending || store.Views()[0].Orders[0].State != Failed {
		t.Fatal("o pedido devia ter falhado por tempo")
	}
	store.Put("p", "Telefone", Snapshot{})
	if len(store.Views()) != 0 || store.Hint("p").Rev != "" {
		t.Fatal("desligar devia apagar tudo")
	}
	store.Put("p", "Telefone", snapshot("r1", Notice{ID: "a"}))
	now = now.Add(keepFor + time.Second)
	store.Expire()
	if len(store.Views()) != 0 {
		t.Fatal("um retrato velho devia sair")
	}
}
