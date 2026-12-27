package lan_test

import (
	"context"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/pairtest"
	"bindnet/backend/internal/pairing/protocol"
)

// Emparelhado, a rede local so se usa por TLS 1.3 com a CA do outro no.
func TestTheLocalNetworkIsSealed(t *testing.T) {
	ca, direct := pairtest.Authority(t)
	other, _ := pairtest.Authority(t)
	p := model.Pairing{ID: "44444444-1111-4111-8111-111111111111", Role: model.RoleIssuer, SharedKey: strings.Repeat("ab", 32), PeerCA: ca, SignatureVersion: 2}
	peer := p
	peer.Role = model.RoleReceiver
	clear := 0
	answer := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS == nil {
			clear++
		}
		r.URL.Path = strings.Replace(r.URL.Path, "/_bindnet/pairing", "/api/mesh/pairing", 1)
		protocol.WriteSigned(w, r, peer, protocol.StatusMessage{State: model.StateActive})
	})
	server := httptest.NewUnstartedServer(answer)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{direct}}
	server.StartTLS()
	defer server.Close()
	ask := func(p model.Pairing, server *httptest.Server) (protocol.StatusMessage, error) {
		var status protocol.StatusMessage
		err := protocol.CallBase(context.Background(), nil, pairtest.Base(server), http.MethodGet, "/"+p.ID+"/status", nil, p, &status)
		return status, err
	}
	if status, err := ask(p, server); err != nil || !status.Authenticated || status.State != model.StateActive {
		t.Fatalf("%+v, %v", status, err)
	}
	forged := p
	forged.PeerCA = other
	if _, err := ask(forged, server); err == nil {
		t.Fatal("aceitou um certificado de outra CA")
	}
	old := httptest.NewUnstartedServer(answer)
	old.TLS = &tls.Config{Certificates: []tls.Certificate{direct}, MaxVersion: tls.VersionTLS12}
	old.StartTLS()
	defer old.Close()
	if _, err := ask(p, old); err == nil {
		t.Fatal("desceu a TLS 1.2")
	}
	plain := httptest.NewServer(answer)
	defer plain.Close()
	if _, err := ask(p, plain); err == nil || clear != 0 {
		t.Fatalf("falou em claro com um no emparelhado (%d pedidos)", clear)
	}
	broken := p
	broken.PeerCA = "nao e um certificado"
	if _, err := ask(broken, plain); err == nil || clear != 0 {
		t.Fatal("sem CA legivel, seguiu em claro")
	}
}
