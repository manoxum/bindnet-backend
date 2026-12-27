package remotecontrol

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"bindnet/backend/internal/remotecontrol/history"
)

func controlled(s *Service, at time.Time, sessions string) {
	s.History().Observe(json.RawMessage(`{"nodes":{"`+pairID+`":{"sessions":[`+sessions+`]}}}`), at)
}

const seen = `{"kind":"control","direction":"in","uses":["control","image"],"medium":"network"}`

func page(t *testing.T, l *history.Ledger, at time.Time) history.Page {
	t.Helper()
	found, err := l.List(context.Background(), at)
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func cleanHistory(t *testing.T, all ...*fakePeers) {
	t.Helper()
	for _, f := range all {
		if _, err := f.db.Exec(`DELETE FROM mesh_session_history`); err != nil {
			t.Fatal(err)
		}
	}
}

func TestHistorySurvivesTheServer(t *testing.T) {
	a, _, pa, pb := pair(t)
	cleanHistory(t, pa, pb)
	at := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
	controlled(a, at, seen)
	if got := page(t, a.History(), at); len(got.Live) != 1 || got.Live[0].State != history.StateLive || got.Live[0].Name != "outro" {
		t.Fatalf("%+v", got)
	}
	// O servidor reinicia e o agente continua: e a mesma sessao, tambem se falou antes da leitura.
	next := history.New(pa.db)
	next.Observe(json.RawMessage(`{"nodes":{"`+pairID+`":{"sessions":[{"kind":"control","direction":"in","uses":["sound"],"medium":"usb"}]}}}`), at.Add(time.Minute))
	got := page(t, next, at.Add(time.Minute))
	if len(got.Live) != 1 || !got.Live[0].StartedAt.Equal(at) || len(got.Live[0].Uses) != 3 || len(got.Live[0].Channels) != 2 {
		t.Fatalf("%+v", got)
	}
	// Caiu tudo: ao voltar, a sessao aparece terminada com hora aproximada.
	last := history.New(pa.db)
	got = page(t, last, time.Now())
	if len(got.Live) != 0 || len(got.Sessions) != 1 || !got.Sessions[0].Approximate || !got.Sessions[0].EndedAt.Equal(at.Add(time.Minute)) {
		t.Fatalf("%+v", got)
	}
	// O no pode desaparecer; o registo fica ate ser limpo.
	if _, err := pa.db.Exec(`DELETE FROM mesh_pairings`); err != nil {
		t.Fatal(err)
	}
	if got = page(t, last, time.Now()); len(got.Sessions) != 1 || got.Sessions[0].Name != "outro" {
		t.Fatalf("%+v", got)
	}
	if n, err := last.Clear(context.Background()); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if got = page(t, last, time.Now()); len(got.Sessions) != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestHistoryIsPrunedAndClearKeepsTheLiveOne(t *testing.T) {
	a, _, pa, pb := pair(t)
	cleanHistory(t, pa, pb)
	if _, err := pa.db.Exec(`INSERT INTO mesh_session_history (id, pairing_id, started_at, last_seen_at, ended_at)
		SELECT gen_random_uuid(), $1::uuid, now() - d * interval '1 day', now() - d * interval '1 day', now() - d * interval '1 day'
		FROM unnest(ARRAY[1, 89, 91, 400]) d`, pairID); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { a.History().Run(ctx, 20*time.Millisecond); close(done) }()
	controlled(a, time.Now(), seen)
	time.Sleep(300 * time.Millisecond)
	cancel()
	<-done
	if got := page(t, a.History(), time.Now()); len(got.Live) != 1 || len(got.Sessions) != 2 {
		t.Fatalf("%d em curso, %d terminadas", len(got.Live), len(got.Sessions))
	}
	if n, err := a.History().Clear(context.Background()); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	if got := page(t, a.History(), time.Now()); len(got.Live) != 1 {
		t.Fatal("limpar nao pode apagar a sessao em curso")
	}
}
