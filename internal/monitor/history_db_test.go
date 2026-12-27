package monitor

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/platform/timeline"
)

// Integracao contra um Postgres descartavel com as migracoes aplicadas.
func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func TestHistoryAggregatesChecks(t *testing.T) {
	db, ctx := openTestDB(t), context.Background()
	now := time.Date(2026, 12, 27, 13, 47, 0, 0, time.UTC)
	if _, err := db.ExecContext(ctx, `DELETE FROM monitor_targets`); err != nil {
		t.Fatal(err)
	}
	var id, idle string
	for name, dest := range map[string]*string{"Loja": &id, "Parado": &idle} {
		if err := db.QueryRowContext(ctx, `INSERT INTO monitor_targets (name, target) VALUES ($1, 'https://exemplo.test') RETURNING id`, name).Scan(dest); err != nil {
			t.Fatal(err)
		}
	}
	record := func(target string, failed bool, latency time.Duration, at time.Time) {
		t.Helper()
		if err := recordCheck(ctx, db, target, failed, latency, at); err != nil {
			t.Fatal(err)
		}
	}
	record(idle, false, time.Millisecond, now.Add(-9*24*time.Hour)) // apagado pela retencao
	record(id, false, 40*time.Millisecond, now)
	record(id, false, 80*time.Millisecond, now)
	record(id, true, 0, now)
	record(id, true, 0, now.Add(-2*time.Hour))
	record("00000000-0000-4000-8000-000000000000", false, 0, now) // alvo ja apagado

	w, _ := timeline.Parse("24h", now)
	history, err := loadHistory(ctx, db, w)
	if err != nil || len(history) != 2 {
		t.Fatalf("%d alvos: %v", len(history), err)
	}
	for _, h := range history {
		if len(h.Points) != w.Points {
			t.Fatalf("%d barras", len(h.Points))
		}
		if h.TargetID == idle {
			if h.Checks != 0 || h.AverageLatencyMs != nil {
				t.Errorf("alvo sem verificacoes = %+v", h)
			}
			continue
		}
		last, failed := h.Points[w.Points-1], h.Points[w.Points-5]
		if h.Checks != 4 || h.Failures != 2 || h.AverageLatencyMs == nil || *h.AverageLatencyMs != 60 {
			t.Errorf("resumo = %+v", h)
		}
		if last.Checks != 3 || last.Failures != 1 || *last.AverageLatencyMs != 60 {
			t.Errorf("ultima barra = %+v (a falha nao entra na media)", last)
		}
		if failed.Checks != 1 || failed.Failures != 1 || failed.AverageLatencyMs != nil {
			t.Errorf("barra so com falhas = %+v", failed)
		}
	}
	var rows int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM monitor_check_buckets`).Scan(&rows); err != nil || rows != 2 {
		t.Fatalf("linhas = %d, %v", rows, err)
	}
}
