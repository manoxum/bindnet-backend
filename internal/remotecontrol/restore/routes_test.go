package restore

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
)

// gatewayHost e um pedido que chega pelo gateway: nem perto, nem com origem a vista.
type gatewayHost struct {
	*fakeHost
	pin []bool
}

func (h *gatewayHost) Signed(*http.Request, string, []byte) (pairing.Pairing, error) {
	return pairing.Pairing{}, nil
}
func (h *gatewayHost) Near(*http.Request, pairing.Pairing) bool  { return false }
func (h *gatewayHost) Tunnelled(*http.Request) bool              { return true }
func (h *gatewayHost) Restored(context.Context, pairing.Pairing) {}
func (h *gatewayHost) Check(_ context.Context, _ pairing.Pairing, _, _ string, pin bool) error {
	h.pin = append(h.pin, pin)
	return nil
}

func TestADeclaredAddressNeverOpensWithThePIN(t *testing.T) {
	host := &gatewayHost{fakeHost: &fakeHost{has: true}}
	own := &PublicIP{at: time.Now(), value: "203.0.113.7"}
	mux := http.NewServeMux()
	RegisterPeer(mux, host, own)
	body := `{"subject":"00112233445566778899aabbccddeeff","passwordProof":"certa","publicAddress":"203.0.113.7"}`
	answered := httptest.NewRecorder()
	mux.ServeHTTP(answered, httptest.NewRequest("POST", "/api/mesh/pairing/n/restore", strings.NewReader(body)))
	t.Log(answered.Code, answered.Body.String())
	if len(host.pin) != 1 || host.pin[0] {
		t.Fatalf("o PIN nao pode valer: %v", host.pin)
	}
}
