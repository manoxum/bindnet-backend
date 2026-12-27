package pairtest

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
)

// Middle esta na rede entre A (que pede) e B (que aceita). Faz com cada um o
// protocolo inteiro, com as suas chaves e a sua CA, a passar pelo outro: e o melhor
// que um intermediario consegue sem partir a criptografia.
type Middle struct {
	t      testing.TB
	ca     string
	Server *httptest.Server
	// A e B sao os enderecos da API verdadeira de cada um.
	A, B string

	mu       sync.Mutex
	asked    protocol.RequestMessage
	toA, toB *Phone
}

// NewMiddle poe o intermediario a escuta.
func NewMiddle(t testing.TB) *Middle {
	ca, direct := Authority(t)
	m := &Middle{t: t, ca: ca}
	m.Server = Serve(t, direct, http.HandlerFunc(m.serve))
	return m
}

func (m *Middle) serve(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	defer m.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	switch suffix := strings.TrimPrefix(r.URL.Path, "/_bindnet/pairing"); {
	case suffix == "/inbox":
		m.request(w, r, body)
	case strings.HasSuffix(suffix, "/accept") && r.Method == http.MethodPost:
		r.URL.Path = "/api/mesh/pairing" + suffix // o caminho que se assina
		m.accept(w, r, body)
	default:
		http.NotFound(w, r)
	}
}

// request troca a chave e a CA de A pelas suas e refaz o compromisso.
func (m *Middle) request(w http.ResponseWriter, r *http.Request, body []byte) {
	if json.Unmarshal(body, &m.asked) != nil {
		m.t.Error("pedido ilegivel")
	}
	forged := m.asked
	m.toB = NewPhone(m.t, m.asked.Fingerprint, model.RoleIssuer)
	m.toB.ID, m.toB.Me.CA = m.asked.ID, m.ca
	mine := m.toB.Request("")
	forged.PublicKey, forged.CA, forged.Commitment = mine.PublicKey, mine.CA, mine.Commitment
	var identity protocol.IdentityMessage
	if err := protocol.CallBase(r.Context(), nil, m.B, http.MethodPost, "/inbox", forged, model.Pairing{}, &identity); err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	_ = json.NewEncoder(w).Encode(identity)
}

// accept responde a B com o numero prometido e faz de B perante A.
func (m *Middle) accept(w http.ResponseWriter, r *http.Request, body []byte) {
	var given protocol.AcceptMessage
	_ = json.Unmarshal(body, &given)
	m.toB.Learn(m.t, given.Fingerprint, given.PublicKey, given.CA)

	m.toA = NewPhone(m.t, given.Fingerprint, model.RoleReceiver)
	m.toA.ID, m.toA.Me.CA = m.asked.ID, m.ca
	m.toA.Learn(m.t, m.asked.Fingerprint, m.asked.PublicKey, m.asked.CA)
	given.PublicKey, given.CA, given.Nonce = m.toA.PublicKey, m.ca, m.toA.Handshake.Nonce
	var revealed protocol.RevealMessage
	if err := protocol.CallBase(r.Context(), nil, m.A, http.MethodPost, "/"+m.asked.ID+"/accept", given, m.toA.Pairing, &revealed); err != nil || len(revealed.Nonce) != 2*signing.NonceSize {
		m.t.Errorf("o intermediario nao enganou A a nivel da assinatura: %v", err)
	}
	protocol.WriteSigned(w, r, m.toB.Pairing, protocol.RevealMessage{Nonce: m.toB.Handshake.Nonce})
}

// Base e o endereco da API entre nos de um servidor de Serve.
func Base(server *httptest.Server) string {
	return netaddr.Base(server.Listener.Addr().String(), Port(server))
}
