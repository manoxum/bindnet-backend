package redemption_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/hotspot/portal"
	"bindnet/backend/internal/hotspot/store/profilestore"
	"bindnet/backend/internal/hotspot/store/subscriptionstore"
)

func TestExpiryReturnsToDefault(t *testing.T) {
	b := newBench(t)
	basic, premium := b.profile("Residencial", "unlimited", nil), b.profile("Premium", "unlimited", nil)
	const other, forever = "aa:00:00:00:00:02", "aa:00:00:00:00:03"
	b.mustRedeem(b.voucher(basic, 0, 7), phone, false)
	b.mustRedeem(b.voucher(basic, 0, 7), other, false)
	b.mustRedeem(b.voucher(basic, 0, 0), forever, false)
	// Como se o servico tivesse estado parado dois dias depois do fim.
	b.exec(`UPDATE hotspot_device_subscriptions SET expires_at = now() - interval '2 days' WHERE mac_address = $1`, phone)
	ended, err := subscriptionstore.ExpireDue(context.Background(), b.db)
	if err != nil || len(ended) != 1 || ended[0].MAC != phone || ended[0].ProfileName != "Residencial" {
		t.Fatalf("%+v, %v", ended, err)
	}
	b.expect(phone, profilestore.DefaultProfileID, -1)
	b.expect(other, basic, 7)
	b.expect(forever, basic, 0)
	var status string
	var onTime bool
	if err := b.db.QueryRow(`SELECT status, ended_at = expires_at FROM hotspot_device_subscriptions WHERE mac_address = $1`, phone).Scan(&status, &onTime); err != nil || status != "expired" || !onTime {
		t.Fatal(status, onTime, err)
	}

	// Vencida mas ainda por tratar: comprar outro perfil nao pergunta nada nem herda atraso.
	b.exec(`UPDATE hotspot_device_subscriptions SET expires_at = now() - interval '1 hour' WHERE mac_address = $1 AND status = 'active'`, other)
	result := b.mustRedeem(b.voucher(premium, 0, 7), other, false)
	b.expect(other, premium, 7)
	if len(result.Events) != 2 || result.Events[0].Type != "subscription_expired" {
		t.Fatalf("%+v", result.Events)
	}
}

// O portal web: 409 com a pergunta, e o resgate depois de confirmar.
func TestPortalAsksBeforeSwitching(t *testing.T) {
	b := newBench(t)
	t.Setenv("CLOVER_DIR", t.TempDir())
	trail, err := audit.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer trail.Disconnect(context.Background())
	mux := http.NewServeMux()
	portal.RegisterRoutes(mux, b.db, b.worker, trail)
	call := func(method, path string, body any) (int, map[string]any) {
		data, _ := json.Marshal(body)
		r := httptest.NewRequest(method, "/api/hotspot/portal"+path, bytes.NewReader(data))
		r.RemoteAddr = "192.168.12.99:5000"
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		var reply map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &reply)
		return w.Code, reply
	}
	const guest = "aa:00:00:00:00:99"
	basic, premium := b.profile("Residencial", "unlimited", nil), b.profile("Premium", "unlimited", nil)
	b.mustRedeem(b.voucher(basic, 0, 7), guest, false)
	code := b.voucher(premium, 0, 30)
	// Perguntar muitas vezes nao conta como adivinhar codigos.
	for range 7 {
		if status, reply := call("POST", "/vouchers/redeem", map[string]any{"code": code}); status != 409 || reply["conflict"] != "profile_switch" || reply["targetProfileName"] != "Premium" {
			t.Fatalf("%d %v", status, reply)
		}
	}
	if status, reply := call("POST", "/vouchers/redeem", map[string]any{"code": code, "confirmSwitch": true}); status != 200 {
		t.Fatalf("%d %v", status, reply)
	}
	if status, me := call("GET", "/me", nil); status != 200 || me["profileName"] != "Premium" || me["subscriptionExpiresAt"] == nil {
		t.Fatalf("%d %v", status, me)
	}
	// Cinco erros travam o dispositivo, mesmo com um codigo bom a seguir.
	for range 5 {
		if status, reply := call("POST", "/vouchers/redeem", map[string]any{"code": "ERRADO", "confirmSwitch": true}); status != 409 || reply["conflict"] != nil {
			t.Fatalf("%d %v", status, reply)
		}
	}
	good := b.voucher(premium, 0, 30)
	if status, _ := call("POST", "/vouchers/redeem", map[string]any{"code": good, "confirmSwitch": true}); status != 409 || b.status(good) != "active" {
		t.Fatal("o limite de tentativas não travou")
	}
}
