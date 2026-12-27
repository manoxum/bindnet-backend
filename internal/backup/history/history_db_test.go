package history

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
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

func TestRecordKeepsFailuresAndExpires(t *testing.T) {
	db, ctx := openTestDB(t), context.Background()
	now := time.Now()
	if _, err := db.ExecContext(ctx, `TRUNCATE backup_results`); err != nil {
		t.Fatal(err)
	}
	for _, r := range []result{
		{finishedAt: now.Add(-100 * 24 * time.Hour), sizeBytes: 1},
		{finishedAt: now, errText: "local: disco cheio"},
	} {
		if err := Record(ctx, db, r.errText, int(r.sizeBytes), r.finishedAt); err != nil {
			t.Fatal(err)
		}
	}
	days, err := Load(ctx, db, now)
	if err != nil || days[Days-1].Failures != 1 || days[Days-1].LastError != "local: disco cheio" {
		t.Fatalf("hoje = %+v, %v", days, err)
	}
	var rows int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM backup_results`).Scan(&rows); err != nil || rows != 1 {
		t.Fatalf("linhas = %d, %v", rows, err)
	}
}
