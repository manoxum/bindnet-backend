package statefile

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestPublishAndRemove(t *testing.T) {
	db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "x.db"))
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
	run(`CREATE TABLE hotspot_config (key TEXT, value TEXT)`)
	run(`CREATE TABLE dns_config (key TEXT, value TEXT)`)
	run(`CREATE TABLE hotspot_channel_history (wifi_interface TEXT, mode TEXT, band TEXT,
		channel INTEGER, success_count INTEGER, failure_count INTEGER, last_result TEXT)`)
	run(`INSERT INTO hotspot_config VALUES ('WIFI_SSID', 'Casa'), ('_DESIRED_STATE', 'up')`)
	run(`INSERT INTO dns_config VALUES ('DNS_LOCAL_TLDS', 'local'), ('OUTRA', 'x')`)
	run(`INSERT INTO hotspot_channel_history VALUES ('wlan0', 'different-interface', '2.4', 6, 2, 1, 'success')`)

	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	Use(ctx, db, db, dir, true)
	if err := Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		t.Helper()
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	if got := read(configName); got != "WIFI_SSID\tCasa\nDNS_LOCAL_TLDS\tlocal\n" {
		t.Fatalf("configuracao: %q", got)
	}
	if got := read(seedName); got != "wlan0\tdifferent-interface\t2.4\t6\t2\t1\tsuccess\n" {
		t.Fatalf("historico: %q", got)
	}
	info, err := os.Stat(filepath.Join(dir, configName))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("o ficheiro leva a senha do Wi-Fi: %v %v", info.Mode(), err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".tmp-1"), []byte("senha"), 0o600); err != nil {
		t.Fatal(err)
	}
	Use(ctx, db, db, dir, false)
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("desligada, nao fica nada: %v", left)
	}
}
