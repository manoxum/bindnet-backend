package usage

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

func TestFlushHourlyUsageAccumulatesAndExpires(t *testing.T) {
	db, ctx := openTestDB(t), context.Background()
	now := time.Date(2026, 12, 27, 13, 47, 0, 0, time.UTC)
	if _, err := db.ExecContext(ctx, `TRUNCATE hotspot_hourly_usage`); err != nil {
		t.Fatal(err)
	}
	flush := func(at time.Time, deltas map[string]*usageDelta) {
		t.Helper()
		if err := flushHourlyUsage(ctx, db, deltas, at); err != nil {
			t.Fatal(err)
		}
	}
	flush(now.Add(-100*24*time.Hour), map[string]*usageDelta{"aa:aa": {download: 9}})
	flush(now, map[string]*usageDelta{"aa:aa": {download: 100, upload: 10}, "bb:bb": {download: 50, upload: 5}})
	flush(now.Add(5*time.Minute), map[string]*usageDelta{"aa:aa": {download: 1, upload: 1}})
	flush(now.Add(time.Hour), nil)
	hours, err := loadHourlyTotals(ctx, db, now.AddDate(-1, 0, 0))
	if err != nil || len(hours) != 1 {
		t.Fatalf("%d horas: %v", len(hours), err)
	}
	if h := hours[0]; !h.hour.Equal(now.Truncate(time.Hour)) || h.download != 151 || h.upload != 16 {
		t.Fatalf("hora = %+v", h)
	}
}
