package dnslog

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

func TestRollupCountsEachQueryOnce(t *testing.T) {
	db, ctx := openTestDB(t), context.Background()
	now := time.Date(2026, 12, 27, 13, 47, 0, 0, time.UTC)
	insert := func(at time.Time, kind string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, `INSERT INTO dns_query_log (at, kind, name) VALUES ($1, $2, 'exemplo.test')`, at, kind); err != nil {
			t.Fatal(err)
		}
	}
	roll := func() {
		t.Helper()
		if err := rollup(ctx, db, now); err != nil {
			t.Fatal(err)
		}
	}
	check := func(name string, queries, blocked int64) Series {
		t.Helper()
		w, _ := timeline.Parse(name, now)
		s, err := loadSeries(ctx, db, w)
		if err != nil || len(s.Points) != w.Points || s.Queries != queries || s.Blocked != blocked {
			t.Fatalf("%s: %d pontos, %d consultas, %d bloqueadas: %v", name, len(s.Points), s.Queries, s.Blocked, err)
		}
		return s
	}
	if _, err := db.ExecContext(ctx, `TRUNCATE dns_query_log, dns_query_buckets`); err != nil {
		t.Fatal(err)
	}
	insert(now.Add(-9*24*time.Hour), "public") // alem da retencao
	insert(now.Add(-3*24*time.Hour), "public")
	insert(now.Add(-2*time.Hour), "blocked")
	insert(now.Add(-time.Minute), "local")
	roll()
	roll() // sem linhas novas nao soma outra vez
	insert(now, "blocked")
	roll()
	check("7d", 4, 2)
	check("24h", 3, 2)
	series := check("1h", 2, 1)
	if last := series.Points[len(series.Points)-1]; last.Queries != 2 || !last.At.Equal(now.Truncate(5*time.Minute)) {
		t.Fatalf("ultimo intervalo = %+v", last)
	}

	// Apagar o registo no painel nao apaga as contagens nem as repete.
	if err := clearEntries(ctx, db); err != nil {
		t.Fatal(err)
	}
	insert(now, "public")
	roll()
	check("7d", 5, 2)

	now = now.Add(9 * 24 * time.Hour)
	roll()
	var left int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM dns_query_buckets`).Scan(&left); err != nil || left != 0 {
		t.Fatalf("ficaram %d intervalos fora da retencao: %v", left, err)
	}
}
