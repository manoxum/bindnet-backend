package snx

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/platform/embedded/store"
)

func TestAccessInEmbeddedStore(t *testing.T) {
	ctx := context.Background()
	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	checkAccess(t, db)
}

// O mesmo SQL tem de servir no PostgreSQL enquanto a area la puder viver.
func TestAccessInPostgres(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`TRUNCATE snx_access, snx_settings`); err != nil {
		t.Fatal(err)
	}
	checkAccess(t, db)
}

func checkAccess(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	if access, err := Store(db)(ctx); err != nil || access.Host || len(access.MACs) != 0 {
		t.Fatalf("sem nada guardado: %+v, %v", access, err)
	}
	for _, want := range []Access{
		{Host: true, MACs: []string{"02:00:00:00:00:02", "02:00:00:00:00:01"}},
		{Host: false, MACs: []string{"02:00:00:00:00:03"}},
	} {
		if err := saveAccess(ctx, db, want); err != nil {
			t.Fatal(err)
		}
		slices.Sort(want.MACs)
		got, err := Store(db)(ctx)
		if err != nil || got.Host != want.Host || !slices.Equal(got.MACs, want.MACs) {
			t.Fatalf("%+v != %+v (%v)", got, want, err)
		}
	}
}
