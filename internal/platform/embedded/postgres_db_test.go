package embedded

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/platform/embedded/rows"
)

// Contra um PostgreSQL descartavel com as migracoes: importar, alterar,
// devolver, e a copia de seguranca igual a que o PostgreSQL faria.
func TestPostgresRoundTrip(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	postgres, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer postgres.Close()
	exec(t, postgres, `DELETE FROM snx_access`)
	exec(t, postgres, `INSERT INTO snx_settings (id, host) VALUES (1, true) ON CONFLICT (id) DO UPDATE SET host = true`)
	exec(t, postgres, `INSERT INTO snx_access (mac) VALUES ('02:00:00:00:00:01'), ('02:00:00:00:00:02')`)
	path := filepath.Join(t.TempDir(), "x.db")
	areas := open(t, postgres, path, ModeOn)
	db := areas.For("snx")

	for _, table := range converted["snx"] {
		var original []byte
		if err := postgres.QueryRow(`SELECT json_agg(t) FROM ` + table + ` t`).Scan(&original); err != nil {
			t.Fatal(err)
		}
		restore, err := areas.BeginRestore(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if err := restore.Table(context.Background(), table, bytes.NewReader(original)); err != nil {
			t.Fatalf("restaurar uma copia do PostgreSQL: %v", err)
		}
		if err := restore.Commit(); err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Describe(context.Background(), db, table)
		if err != nil {
			t.Fatal(err)
		}
		if err := rows.Verify(context.Background(), postgres, db, table, columns); err != nil {
			t.Fatal(err)
		}
	}
	exec(t, db, `DELETE FROM snx_access WHERE mac = '02:00:00:00:00:02'`)
	_ = areas.Close()
	open(t, postgres, path, ModeReturn)
	if count(t, postgres, "snx_access") != 1 {
		t.Fatal("a devolucao nao chegou ao PostgreSQL")
	}
}
