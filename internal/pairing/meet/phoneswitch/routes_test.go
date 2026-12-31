package phoneswitch

import (
	"context"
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

type fake struct{ allowed, enabled bool }

func (f *fake) Allowed(context.Context, string) (bool, error) { return f.allowed, nil }
func (f *fake) Allow(context.Context, string, bool) error     { return nil }
func (f *fake) Enabled(context.Context) bool                  { return f.enabled }
func (f *fake) SetEnabled(_ context.Context, on bool) error   { f.enabled = on; return nil }

var recorded []string

func ask(f *fake, method, body, signed, channel, source string) *httptest.ResponseRecorder {
	s := &service{pairings: fakePairings{}, store: f, record: func(_ context.Context, event, _ string, _ map[string]any) { recorded = append(recorded, event) }}
	mux := http.NewServeMux()
	s.registerPhone(mux)
	request := httptest.NewRequest(method, "/api/mesh/pairing/p/find-by-id", strings.NewReader(body))
	request.Header.Set("X-Test", signed)
	request.Header.Set("X-Bindnet-Channel", channel)
	request.Header.Set("X-Forwarded-For", source)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	return response
}

func TestWithoutPermissionSignatureOrDirectLinkNothingChanges(t *testing.T) {
	f := &fake{enabled: true}
	if got := ask(f, http.MethodGet, "", "signed", "direct", "192.0.2.9"); strings.TrimSpace(got.Body.String()) != `{"allowed":false}` {
		t.Fatal(got.Body.String())
	}
	for _, c := range []struct {
		allowed                 bool
		signed, channel, source string
		code                    int
	}{
		{false, "signed", "direct", "192.0.2.9", http.StatusForbidden},
		{true, "", "direct", "192.0.2.9", http.StatusUnauthorized},
		{true, "signed", "gateway", "", http.StatusForbidden},
	} {
		f.allowed = c.allowed
		if code := ask(f, http.MethodPut, `{"enabled":false}`, c.signed, c.channel, c.source).Code; code != c.code || !f.enabled {
			t.Fatal(c, code)
		}
	}
}

func TestAnAllowedPhoneSwitchesAndItIsAudited(t *testing.T) {
	f := &fake{allowed: true}
	recorded = nil
	got := ask(f, http.MethodPut, `{"enabled":true}`, "signed", "direct", "192.0.2.9")
	if !f.enabled || strings.TrimSpace(got.Body.String()) != `{"allowed":true,"enabled":true}` || !slices.Equal(recorded, []string{"mobile_find_by_id_changed"}) {
		t.Fatal(got.Body.String(), recorded)
	}
	if code := ask(f, http.MethodPut, `{}`, "signed", "direct", "192.0.2.9").Code; code != http.StatusBadRequest {
		t.Fatal(code)
	}
}
