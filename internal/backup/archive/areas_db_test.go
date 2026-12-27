package archive

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/platform/embedded"
)

// Uma copia feita so com o PostgreSQL restaura-se com a area na base embutida,
// e a copia seguinte le-a de la.
func TestBackupAcrossBothStores(t *testing.T) {
	dsn := os.Getenv("BINDNET_BACKUP_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_BACKUP_TEST_DATABASE_URL nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := context.Background()
	if _, err := db.Exec(`DELETE FROM snx_access`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO snx_access (mac) VALUES ('02:00:00:00:00:01')`); err != nil {
		t.Fatal(err)
	}
	before, err := Export(ctx, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	areas, err := embedded.OpenAreas(ctx, db, filepath.Join(t.TempDir(), "x.db"), embedded.ModeOn)
	if err != nil {
		t.Fatal(err)
	}
	defer areas.Close()
	store := areas.For("snx")
	if _, err := store.Exec(`DELETE FROM snx_access`); err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, db, areas, before); err != nil {
		t.Fatal(err)
	}
	after, err := Export(ctx, db, areas)
	if err != nil {
		t.Fatal(err)
	}
	var here, there int
	_ = store.QueryRow(`SELECT count(*) FROM snx_access WHERE mac = '02:00:00:00:00:01'`).Scan(&here)
	_ = db.QueryRow(`SELECT count(*) FROM snx_access`).Scan(&there)
	if here != 1 || there != 1 || len(after.Tables) != len(before.Tables) || len(after.Tables["snx_access"]) < 10 {
		t.Fatalf("embutida=%d PostgreSQL=%d tabelas=%d/%d", here, there, len(after.Tables), len(before.Tables))
	}
}
