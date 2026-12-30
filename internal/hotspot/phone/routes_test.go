package phone

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing"
)

type fakePairings struct{}

func (fakePairings) SignedMobile(r *http.Request, id string, _ []byte) (pairing.Pairing, error) {
	if r.Header.Get("X-Test") != "signed" {
		return pairing.Pairing{}, errors.New("recusado")
	}
	return pairing.Pairing{ID: id, PeerName: "Telefone", SharedKey: "00"}, nil
}

func (fakePairings) MobileLive(_ context.Context, id string) (pairing.Pairing, bool) {
	return pairing.Pairing{ID: id}, true
}

// fake nunca toca no hotspot: so anota o que lhe pediram.
type fake struct {
	allowed bool
	running bool
	did     []string
}

func (f *fake) Allowed(context.Context, string) (bool, error) { return f.allowed, nil }
func (f *fake) Status(context.Context) (map[string]any, error) {
	return map[string]any{"running": f.running}, nil
}
func (f *fake) Config(context.Context) (map[string]string, error) {
	return map[string]string{"WIFI_SSID": "Casa", "WIFI_PASSWORD": "segredo-comprido"}, nil
}
func (f *fake) Devices(*http.Request) ([]device, error) {
	return []device{{Name: "Telefone", IP: "192.0.2.7"}}, nil
}
func (f *fake) Start() (int, error)     { f.did = append(f.did, "start"); return 0, nil }
func (f *fake) Stop() ([]string, error) { f.did = append(f.did, "stop"); return nil, nil }
func (f *fake) Apply() error            { f.did = append(f.did, "apply"); return nil }
func (f *fake) Save(context.Context, map[string]string) error {
	f.did = append(f.did, "save")
	return nil
}

func ask(f *fake, method, path, body, channel, source string) *httptest.ResponseRecorder {
	s := &service{pairings: fakePairings{}, machine: f, record: func(context.Context, string, string, map[string]any) {}}
	mux := http.NewServeMux()
	s.registerPhone(mux)
	request := httptest.NewRequest(method, "/api/mesh/pairing/p/hotspot"+path, strings.NewReader(body))
	request.Header.Set("X-Test", "signed")
	request.Header.Set("X-Bindnet-Channel", channel)
	request.Header.Set("X-Forwarded-For", source)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

func TestWithoutPermissionNothingIsShownOrDone(t *testing.T) {
	f := &fake{running: true}
	shown := ask(f, http.MethodGet, "", "", "direct", "192.0.2.9")
	if strings.TrimSpace(shown.Body.String()) != `{"allowed":false}` {
		t.Fatal(shown.Body.String())
	}
	for _, path := range []string{"/start", "/stop", "/password"} {
		if code := ask(f, http.MethodPost, path, `{}`, "direct", "192.0.2.9").Code; code != http.StatusForbidden {
			t.Fatal(path, code)
		}
	}
	if len(f.did) != 0 {
		t.Fatal(f.did)
	}
}

func TestTheGatewayNeverManagesTheHotspot(t *testing.T) {
	f := &fake{allowed: true, running: true}
	if code := ask(f, http.MethodGet, "", "", "gateway", "192.0.2.9").Code; code != http.StatusForbidden {
		t.Fatal(code)
	}
	if code := ask(f, http.MethodPost, "/stop", `{"confirmSelfCut":true}`, "gateway", "").Code; code != http.StatusForbidden || len(f.did) != 0 {
		t.Fatal(code, f.did)
	}
}

func TestStoppingFromTheHotspotItselfAsksFirst(t *testing.T) {
	f := &fake{allowed: true, running: true}
	var v view
	if err := json.Unmarshal(ask(f, http.MethodGet, "", "", "direct", "192.0.2.7").Body.Bytes(), &v); err != nil || !v.ViaHotspot || v.State != "on" {
		t.Fatal(v, err)
	}
	if code := ask(f, http.MethodPost, "/stop", `{}`, "direct", "192.0.2.7").Code; code != http.StatusConflict || len(f.did) != 0 {
		t.Fatal(code, f.did)
	}
	ask(f, http.MethodPost, "/stop", `{"confirmSelfCut":true}`, "direct", "192.0.2.7")
	if !slices.Equal(f.did, []string{"stop"}) {
		t.Fatal(f.did)
	}
}

func TestSavingTheNetworkOnlyRestartsItWhenOn(t *testing.T) {
	const body = `{"ssid":"Nova","password":"outra-comprida"}`
	off, on := &fake{allowed: true}, &fake{allowed: true, running: true}
	ask(off, http.MethodPut, "/network", body, "direct", "192.0.2.9")
	ask(on, http.MethodPut, "/network", body, "direct", "192.0.2.9")
	if !slices.Equal(off.did, []string{"save"}) || !slices.Equal(on.did, []string{"save", "apply"}) {
		t.Fatal(off.did, on.did)
	}
	if code := ask(off, http.MethodPut, "/network", `{"ssid":"Nova","password":"curta"}`, "direct", "192.0.2.9").Code; code != http.StatusBadRequest {
		t.Fatal(code)
	}
}
