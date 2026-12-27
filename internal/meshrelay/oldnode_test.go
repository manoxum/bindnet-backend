package meshrelay

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/store"
)

func trusting(caPEM string) *tls.Config {
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM([]byte(caPEM))
	return &tls.Config{RootCAs: roots}
}

// withoutRelay faz de Bindnet anterior a repartilha: a resposta ao status sai
// sem esse campo, e bem assinada.
type withoutRelay struct {
	http.ResponseWriter
	node    *testNode
	request *http.Request
}

func (w *withoutRelay) Write(raw []byte) (int, error) {
	var body map[string]json.RawMessage
	if json.Unmarshal(raw, &body) != nil || body["relay"] == nil {
		return w.ResponseWriter.Write(raw)
	}
	delete(body, "relay")
	id := strings.Split(strings.TrimPrefix(w.request.URL.Path, "/api/mesh/pairing/"), "/")[0]
	p, err := store.Get(context.Background(), w.node.Node.DB, id)
	if err != nil {
		return 0, err
	}
	protocol.WriteSigned(w.ResponseWriter, w.request, p, body)
	return len(raw), nil
}

// C antigo nao saberia que o acesso e a favor de outro: B nao o repassa.
func TestOldOwnerIsNotRelayed(t *testing.T) {
	n := three(t, func(n *nodes) { n.c.old = true })
	choices, err := n.b.Relay.Choices(context.Background())
	if err != nil || len(choices) != 1 || choices[0].Blocked == "" {
		t.Fatalf("escolhas = %+v, %v", choices, err)
	}
	if n.b.Relay.Set(context.Background(), n.ab, choices) == nil {
		t.Fatal("aceitou repassar o servico de um no antigo")
	}
	// Mesmo com a escolha ja guardada (C voltou a uma versao anterior).
	if _, err := n.b.Node.DB.Exec(`INSERT INTO mesh_relay_offers (pairing_id, service, owner_fingerprint) VALUES ($1::uuid, $2, $3)`, n.ab, service, fpC); err != nil {
		t.Fatal(err)
	}
	n.b.Node.Changed()
	n.sync()
	if n.used(t) != "" || n.status(t) != http.StatusForbidden {
		t.Fatal("um servico de um no antigo foi repassado")
	}
}

// B antigo no meio: A nao recebe rotas, e um pedido forcado nao passa. O
// emparelhamento entre eles continua a funcionar.
func TestOldMiddleDoesNotRelay(t *testing.T) {
	n := three(t, func(n *nodes) { n.b.old = true })
	n.repass(t)
	n.sync()
	if n.used(t) != "" {
		t.Fatal("A recebeu uma rota de um no que nao repassa")
	}
	if status := n.status(t); status < 400 {
		t.Fatalf("estado = %d", status)
	}
	if p, err := store.Get(context.Background(), n.a.Node.DB, n.ab); err != nil || !p.Live(time.Now()) || !p.PeerOfferEnabled {
		t.Fatalf("o emparelhamento com o no antigo deixou de funcionar: %v", err)
	}
}
