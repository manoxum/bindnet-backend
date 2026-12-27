package ways

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/reach"
)

// Pelo gateway, um no que ja terminou o emparelhamento recusa o fio e prova-o: so
// entao se le o estado, assinado, sem o TLS dos dois. Sem prova, o servidor do
// gateway que invente uma recusa nao consegue ver o pedido.
func TestOnlyAProvenRefusalSkipsTheTunnel(t *testing.T) {
	for _, proven := range []bool{true, false} {
		p := newPeer(t, "https://example.com")
		p.pair.Role, p.pair.SignatureVersion, p.pair.State = model.RoleIssuer, 2, model.StateActive
		other := p.pair
		other.Role = model.RoleReceiver
		var asked []string
		server := publicGateway(t, func(w http.ResponseWriter, r *http.Request) {
			asked = append(asked, r.URL.Path[strings.LastIndex(r.URL.Path, "/"):])
			r.URL.Path = strings.Replace(r.URL.Path, "/_bindnet/pairing", "/api/mesh/pairing", 1)
			if strings.HasSuffix(r.URL.Path, "/sealed") {
				if proven && protocol.Verified(r, other, nil) {
					protocol.Refuse(w, r, other, http.StatusUnauthorized)
				}
				http.Error(w, "nao autorizado", http.StatusUnauthorized)
				return
			}
			protocol.WriteSigned(w, r, other, protocol.StatusMessage{State: model.StateRevokedLocal})
		})
		network(t, map[string]*httptest.Server{"example.com:443": server})
		var status protocol.StatusMessage
		// O pedido simples usa o transporte normal; aqui leva-se tambem ao servidor de ensaio.
		before := http.DefaultTransport
		http.DefaultTransport = &http.Transport{DialContext: reach.Dial, TLSClientConfig: server.Client().Transport.(*http.Transport).TLSClientConfig}
		err := (&Ways{}).Call(t.Context(), p.pair, "80", "GET", "/"+pairID+"/status", nil, &status)
		http.DefaultTransport = before
		if proven && (err != nil || status.State != model.StateRevokedLocal || len(asked) != 2) {
			t.Fatalf("%v %+v %v", err, status, asked)
		}
		if !proven && (err == nil || len(asked) != 1) {
			t.Fatalf("uma recusa sem prova abriu o pedido: %v %v", err, asked)
		}
	}
}
