package redemption_test

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"bindnet/backend/internal/hotspot/store/profilestore"
	"bindnet/backend/internal/hotspot/store/subscriptionstore"
	"bindnet/backend/internal/hotspot/vouchers/redemption"
	"bindnet/backend/internal/workerapi"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const gigabyte = int64(1) << 30

// bench e um Postgres descartavel com as migracoes (BINDNET_TEST_DATABASE_URL_A)
// e um worker de brincar num socket temporario: nada toca no hotspot real.
type bench struct {
	*testing.T
	db     *sql.DB
	worker *workerapi.Client
	serial int
}

func newBench(t *testing.T) *bench {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	dir, err := os.MkdirTemp("", "w") // t.TempDir passa do limite de um socket Unix
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	listener, err := net.Listen("unix", filepath.Join(dir, "w.sock"))
	if err != nil {
		t.Fatal(err)
	}
	server := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/hotspot/clients" {
			fmt.Fprint(w, `[{"mac":"aa:00:00:00:00:99","ip":"192.168.12.99"}]`)
			return
		}
		fmt.Fprint(w, `{}`)
	})}
	go server.Serve(listener)
	t.Cleanup(func() { server.Close() })
	b := &bench{T: t, db: db, worker: workerapi.New(listener.Addr().String())}
	b.exec(`TRUNCATE hotspot_vouchers, hotspot_voucher_batches, hotspot_device_subscriptions, hotspot_device_info,
		hotspot_device_credit, hotspot_device_credit_history, hotspot_device_limits`)
	b.exec(`DELETE FROM hotspot_profiles WHERE NOT is_default`)
	b.exec(`INSERT INTO hotspot_config (key, value) VALUES ('WIFI_INTERFACE', 'teste0') ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	return b
}

func (b *bench) exec(query string, args ...any) {
	b.Helper()
	if _, err := b.db.Exec(query, args...); err != nil {
		b.Fatalf("%s: %v", query, err)
	}
}

func (b *bench) profile(name, limitType string, plafond *int64) string {
	b.Helper()
	var id string
	if err := b.db.QueryRow(`INSERT INTO hotspot_profiles (name, limit_type, credit_plafond_bytes) VALUES ($1, $2, $3) RETURNING id`,
		name, limitType, plafond).Scan(&id); err != nil {
		b.Fatal(err)
	}
	return id
}

// voucher grava um codigo; days 0 = sem prazo, profile "" = voucher antigo.
func (b *bench) voucher(profile string, amount int64, days int) string {
	b.Helper()
	b.serial++
	code := fmt.Sprintf("TEST-%04d", b.serial)
	b.exec(`INSERT INTO hotspot_vouchers (code, amount_bytes, profile_id, subscription_duration_value)
		VALUES ($1, $2, NULLIF($3, '')::uuid, NULLIF($4, 0))`, code, amount, profile, days)
	return code
}

func (b *bench) redeem(code, mac string, confirm bool) (redemption.Result, error) {
	return redemption.Redeem(context.Background(), b.db, b.worker, code, mac, confirm)
}

func (b *bench) mustRedeem(code, mac string, confirm bool) redemption.Result {
	b.Helper()
	result, err := b.redeem(code, mac, confirm)
	if err != nil {
		b.Fatalf("%s: %v", code, err)
	}
	return result
}

func (b *bench) status(code string) (status string) {
	b.Helper()
	if err := b.db.QueryRow(`SELECT status FROM hotspot_vouchers WHERE code = $1`, code).Scan(&status); err != nil {
		b.Fatal(err)
	}
	return status
}

// expect confere o perfil do dispositivo e quantos dias faltam (-1 = sem subscricao, 0 = sem prazo).
func (b *bench) expect(mac, profile string, days int) {
	b.Helper()
	if got, err := profilestore.DeviceProfileID(b.db, mac); err != nil || got != profile {
		b.Fatalf("perfil de %s = %s (%v), esperava %s", mac, got, err, profile)
	}
	s, err := subscriptionstore.Active(b.db, mac)
	if err != nil {
		b.Fatal(err)
	}
	switch {
	case days < 0:
		if s != nil {
			b.Fatalf("subscricao inesperada: %+v", s)
		}
	case s == nil || s.ProfileID != profile:
		b.Fatalf("subscricao = %+v", s)
	case days == 0:
		if s.ExpiresAt != nil {
			b.Fatalf("esperava sem prazo, acaba em %s", s.ExpiresAt)
		}
	default:
		want := time.Now().AddDate(0, 0, days)
		if s.ExpiresAt == nil || s.ExpiresAt.Sub(want).Abs() > time.Minute {
			b.Fatalf("acaba em %v, esperava cerca de %s", s.ExpiresAt, want)
		}
	}
}
