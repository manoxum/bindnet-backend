package trace

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// So numa base descartavel com as migracoes, e com mesh_trace vazia: o rasto
// nao se apaga, nem nos ensaios.
func ledger(t *testing.T) *Ledger {
	t.Helper()
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return New(db)
}

func TestTraceOnlyGrows(t *testing.T) {
	l, ctx := ledger(t), context.Background()
	// Uma linha fora do prazo, a unica que a limpeza pode levar.
	if _, err := l.db.Exec(`INSERT INTO mesh_trace (id, recorded_at) VALUES ($1, CURRENT_TIMESTAMP - INTERVAL '200 days')`, newID()); err != nil {
		t.Fatal(err)
	}
	if removed, err := l.Prune(ctx, time.Now()); err != nil || removed != 1 {
		t.Fatalf("limpeza: %v %d", err, removed)
	}
	first := sample()
	first.ID, first.Details = newID(), map[string]any{"port": 22}
	for _, e := range []Event{first, first, sample()} {
		if err := l.Record(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	found, err := l.List(ctx, Filter{Limit: 10})
	if err != nil || len(found) < 2 || found[1].ID != first.ID || found[0].PrevHash != found[1].Hash {
		t.Fatalf("%v %+v", err, found)
	}
	if check, err := l.Verify(ctx); err != nil || !check.OK {
		t.Fatalf("%v %+v", err, check)
	}
	for _, query := range []string{`UPDATE mesh_trace SET object = 'x'`, `DELETE FROM mesh_trace`, `TRUNCATE mesh_trace`} {
		if _, err := l.db.Exec(query); err == nil {
			t.Fatalf("aceite: %s", query)
		}
	}
	if err := l.SetKeepDays(ctx, MinDays-1); err != ErrDays {
		t.Fatal("retencao curta aceite")
	}
	if err := l.SetKeepDays(ctx, MinDays); err != nil {
		t.Fatal(err)
	}
	if days, err := l.KeepDays(ctx); err != nil || days != MinDays {
		t.Fatalf("%v %d", err, days)
	}
	if removed, err := l.Prune(ctx, time.Now()); err != nil || removed != 0 {
		t.Fatalf("%v %d", err, removed)
	}
}
