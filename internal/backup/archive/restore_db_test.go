package archive

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Integracao contra um Postgres com todas as migracoes aplicadas. Variavel
// propria (BINDNET_BACKUP_TEST_DATABASE_URL), nunca o banco do stack nem o
// dos outros testes: o restauro faz TRUNCATE de ~45 tabelas e repoe
// linhas, o que interfere com testes de outros pacotes em paralelo.
func TestExportRestoreRoundTrip(t *testing.T) {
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
	mustExec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	// Uma tabela nova que refira outra da copia impediria todo o restauro.
	var missing string
	listed := make([]string, len(tables))
	for i, t := range tables {
		listed[i] = t.name
	}
	if err := db.QueryRowContext(ctx, `SELECT COALESCE(string_agg(DISTINCT conrelid::regclass::text, ', '), '') FROM pg_constraint
WHERE contype = 'f' AND confrelid::regclass::text = ANY(string_to_array($1, ',')) AND NOT conrelid::regclass::text = ANY(string_to_array($1, ','))`, strings.Join(listed, ",")).Scan(&missing); err != nil || missing != "" {
		t.Fatalf("faltam na copia: %s (%v)", missing, err)
	}
	mustExec(`DELETE FROM monitor_events`)
	mustExec(`DELETE FROM monitor_targets`)
	mustExec(`INSERT INTO panel_config (key, value) VALUES ('BACKUP_TEST', 'antes') ON CONFLICT (key) DO UPDATE SET value = 'antes'`)
	mustExec(`INSERT INTO monitor_targets (name, kind, target) VALUES ('Teste', 'http', 'https://exemplo')`)
	mustExec(`INSERT INTO monitor_events (target_id, status) SELECT id, 'up' FROM monitor_targets LIMIT 1`)
	const profile = "00000000-0000-0000-0000-000000000001"
	mustExec(`DELETE FROM hotspot_device_subscriptions`)
	mustExec(`INSERT INTO hotspot_device_subscriptions (mac_address, profile_id, expires_at) VALUES ('aa:00:00:00:00:01', $1, '2030-01-31T10:00:00Z')`, profile)

	snap, err := Export(ctx, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Seal("frase-passe-de-teste", snap)
	if err != nil {
		t.Fatal(err)
	}
	mustExec(`UPDATE panel_config SET value = 'depois' WHERE key = 'BACKUP_TEST'`)
	mustExec(`DELETE FROM monitor_targets`)

	opened, err := Open("frase-passe-de-teste", data)
	if err != nil {
		t.Fatal(err)
	}
	if err := Restore(ctx, db, nil, opened); err != nil {
		t.Fatal(err)
	}
	var value string
	if err := db.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = 'BACKUP_TEST'`).Scan(&value); err != nil || value != "antes" {
		t.Fatalf("panel_config = %q, %v", value, err)
	}
	var targets, events int
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM monitor_targets`).Scan(&targets)
	_ = db.QueryRowContext(ctx, `SELECT count(*) FROM monitor_events`).Scan(&events)
	if targets != 1 || events != 1 {
		t.Fatalf("targets=%d events=%d (eventos nao entram na copia e nao podem ser apagados)", targets, events)
	}
	// O tempo comprado volta tal como estava, e a proxima subscricao tem id livre.
	var end string
	if err := db.QueryRowContext(ctx, `SELECT to_char(expires_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI') FROM hotspot_device_subscriptions WHERE status = 'active'`).Scan(&end); err != nil || end != "2030-01-31 10:00" {
		t.Fatalf("subscricao = %q, %v", end, err)
	}
	mustExec(`INSERT INTO hotspot_device_subscriptions (mac_address, profile_id) VALUES ('aa:00:00:00:00:02', $1)`, profile)
	// Copia de um schema mais novo e recusada.
	opened.Schema = "99999999999999_futuro"
	if err := Restore(ctx, db, nil, opened); err == nil {
		t.Fatal("schema mais novo deve ser recusado")
	}
}
