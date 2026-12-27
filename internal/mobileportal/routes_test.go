package mobileportal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/hotspot"
	"bindnet/backend/internal/hotspot/vouchers"
	"bindnet/backend/internal/pairing"
)

const base = "/api/mesh/pairing/d7a1775c-0fe5-411d-8f3c-2aa3d073184d/portal"

type fakePairings struct{ refuse bool }

func (f fakePairings) SignedMobile(*http.Request, string, []byte) (pairing.Pairing, error) {
	if f.refuse {
		return pairing.Pairing{}, errors.New("assinatura")
	}
	return pairing.Pairing{PeerName: "celular", SharedKey: strings.Repeat("00", 32)}, nil
}

type fakePortal struct{ redeemed, read string }

func (f *fakePortal) Identify(_ context.Context, ip string) (string, bool) {
	return "aa:bb:cc:dd:ee:ff", ip == "192.168.12.5"
}
func (f *fakePortal) Overview(context.Context, string) (hotspot.PortalOverview, error) {
	return hotspot.PortalOverview{}, nil
}
func (f *fakePortal) Redeem(_ context.Context, _, code string, confirmSwitch bool) error {
	if code == "TROCA" && !confirmSwitch {
		return &hotspot.VoucherConflict{Kind: "profile_switch", CurrentProfileName: "Casa", TargetProfileName: "Premium"}
	}
	if code == "MAU" {
		return vouchers.ErrInvalid
	}
	f.redeemed = code
	return nil
}
func (f *fakePortal) MarkRead(_ context.Context, _, id string) error {
	f.read = id
	return nil
}

func call(p *fakePortal, pairings fakePairings, method, path, body, channel, forwarded string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	RegisterRoutes(mux, pairings, p)
	r := httptest.NewRequest(method, base+path, strings.NewReader(body))
	r.Header.Set("X-Bindnet-Channel", channel)
	r.Header.Set("X-Forwarded-For", forwarded)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func connected(t *testing.T, w *httptest.ResponseRecorder) bool {
	t.Helper()
	var reply struct {
		Connected bool `json:"connected"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &reply) != nil {
		t.Fatalf("resposta %d %s", w.Code, w.Body)
	}
	if w.Header().Get(pairing.HeaderSignature) == "" {
		t.Fatal("resposta sem assinatura")
	}
	return reply.Connected
}

func TestPortalOnlyForDeviceSeenByNginx(t *testing.T) {
	p := &fakePortal{}
	if !connected(t, call(p, fakePairings{}, "GET", "", "", "direct", "192.168.12.5")) {
		t.Fatal("dispositivo do hotspot sem portal")
	}
	// Um X-Forwarded-For do proprio celular fica antes do IP posto pelo nginx.
	if connected(t, call(p, fakePairings{}, "GET", "", "", "direct", "192.168.12.5, 192.168.1.9")) {
		t.Fatal("aceitou um IP indicado pelo celular")
	}
	if connected(t, call(p, fakePairings{}, "GET", "", "", "gateway", "192.168.12.5")) {
		t.Fatal("o gateway nao prova que o celular esta no hotspot")
	}
	if w := call(p, fakePairings{refuse: true}, "GET", "", "", "direct", "192.168.12.5"); w.Code != http.StatusUnauthorized {
		t.Fatalf("sem assinatura: %d", w.Code)
	}
}

func TestRedeemAndRead(t *testing.T) {
	p := &fakePortal{}
	if w := call(p, fakePairings{}, "POST", "/redeem", `{"code":"BOM"}`, "direct", "192.168.1.9"); w.Code != http.StatusConflict || p.redeemed != "" {
		t.Fatalf("fora do hotspot: %d", w.Code)
	}
	if w := call(p, fakePairings{}, "POST", "/redeem", `{"code":"MAU"}`, "direct", "192.168.12.5"); w.Code != http.StatusConflict {
		t.Fatalf("voucher invalido: %d", w.Code)
	}
	if !connected(t, call(p, fakePairings{}, "POST", "/redeem", `{"code":"BOM"}`, "direct", "192.168.12.5")) || p.redeemed != "BOM" {
		t.Fatal("voucher nao resgatado")
	}
	if w := call(p, fakePairings{}, "POST", "/read", `{"id":"x"}`, "direct", "192.168.12.5"); w.Code != http.StatusBadRequest {
		t.Fatalf("aviso invalido: %d", w.Code)
	}
	id := "11111111-2222-3333-4444-555555555555"
	if !connected(t, call(p, fakePairings{}, "POST", "/read", `{"id":"`+id+`"}`, "direct", "192.168.12.5")) || p.read != id {
		t.Fatal("aviso nao confirmado")
	}
}

func TestSwitchIsAskedToTheApp(t *testing.T) {
	p := &fakePortal{}
	// Um app antigo nao diz confirmSwitch: recebe um texto que se percebe.
	old := call(p, fakePairings{}, "POST", "/redeem", `{"code":"TROCA"}`, "direct", "192.168.12.5")
	if old.Code != http.StatusConflict || !strings.Contains(old.Body.String(), "não foi gasto") || strings.Contains(old.Body.String(), "{") {
		t.Fatalf("app antigo: %d %s", old.Code, old.Body)
	}
	asked := call(p, fakePairings{}, "POST", "/redeem", `{"code":"TROCA","confirmSwitch":false}`, "direct", "192.168.12.5")
	if !connected(t, asked) || !strings.Contains(asked.Body.String(), `"targetProfileName":"Premium"`) || p.redeemed != "" {
		t.Fatalf("app novo: %s", asked.Body)
	}
	done := call(p, fakePairings{}, "POST", "/redeem", `{"code":"TROCA","confirmSwitch":true}`, "direct", "192.168.12.5")
	if !connected(t, done) || strings.Contains(done.Body.String(), "conflict") || p.redeemed != "TROCA" {
		t.Fatalf("confirmado: %s", done.Body)
	}
}
