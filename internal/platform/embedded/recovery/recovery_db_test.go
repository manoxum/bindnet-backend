package recovery

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Corre contra um PostgreSQL descartavel com as migracoes aplicadas.
func TestRecoverWithoutOverwriting(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	ctx := context.Background()
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	run := func(query string) {
		t.Helper()
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	run(`DELETE FROM snx_access; INSERT INTO snx_access (mac) VALUES ('aa:bb:cc:dd:ee:ff')`)
	run(`INSERT INTO dns_config (key, value, updated_at) VALUES ('ENSAIO', '1', now()) ON CONFLICT DO NOTHING`)
	t.Cleanup(func() { _, _ = db.Exec(`DELETE FROM snx_access; DELETE FROM dns_config WHERE key = 'ENSAIO'`) })

	dir := filepath.Join(t.TempDir(), "destino")
	check := func(report Report, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Contains(report.Recovered, Table{"snx_access", 1}) {
			t.Fatalf("recuperadas: %v", report.Recovered)
		}
		if !slices.ContainsFunc(report.Missing, func(x Table) bool { return x.Name == "dns_config" }) {
			t.Fatalf("o que fica de fora tem de se dizer: %v", report.Missing)
		}
	}
	check(Run(ctx, db, Options{Dir: dir, DryRun: true}))
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("a simulacao nao pode criar nada")
	}
	check(Run(ctx, db, Options{Dir: dir}))
	info, err := os.Stat(filepath.Join(dir, FileName))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("ficheiro: %v %v", info, err)
	}
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Fatalf("so a base fica na pasta: %v", left)
	}
	if _, err := Run(ctx, db, Options{Dir: dir}); err == nil {
		t.Fatal("escreveu por cima sem --overwrite")
	}
	check(Run(ctx, db, Options{Dir: dir, Overwrite: true}))
}
