package meshdirect

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/agentlink/agenttest"
	"bindnet/backend/internal/pairing"
)

const (
	pairID = "11111111-2222-4333-8444-555555555555"
	online = `{"services":{"` + pairID + `":[{"kind":"p2p"}]}}`
)

// known faz de emparelhamentos deste no.
type known struct {
	pair     pairing.Pairing
	accepted atomic.Bool
	dialed   atomic.Int32
	dial     func() (io.ReadWriteCloser, error)
}

func (k *known) Live(context.Context) ([]pairing.Pairing, error) {
	return []pairing.Pairing{k.pair}, nil
}
func (k *known) LiveByID(_ context.Context, id string) (pairing.Pairing, error) {
	if id != k.pair.ID {
		return pairing.Pairing{}, pairing.ErrNotLive
	}
	return k.pair, nil
}
func (k *known) SignedLive(r *http.Request, id string, _ []byte) (pairing.Pairing, error) {
	if r.Header.Get(pairing.HeaderSignature) != "boa" {
		return pairing.Pairing{}, pairing.ErrNotLive
	}
	return k.LiveByID(r.Context(), id)
}
func (k *known) DirectServices(context.Context) (map[string]bool, error) {
	return map[string]bool{k.pair.ID: k.accepted.Load()}, nil
}
func (k *known) DialPeer(_ context.Context, _ pairing.Pairing, suffix, name string) (io.ReadWriteCloser, error) {
	k.dialed.Add(1)
	if suffix != introduce || name != agentlink.Upgrade || k.dial == nil {
		return nil, io.ErrClosedPipe
	}
	return k.dial()
}

func certificate(t *testing.T, name string) (tls.Certificate, string) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "teste"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign, DNSNames: []string{name}}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

type rig struct {
	*Service
	known  *known
	agent  *agenttest.Agent
	status atomic.Value
}

// start liga este no, pelo agente, ao servico far do outro.
func start(t *testing.T, far http.HandlerFunc) *rig {
	server := httptest.NewUnstartedServer(far)
	cert, ca := certificate(t, pairing.DirectDomain)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{cert}}
	server.StartTLS()
	r := &rig{known: &known{pair: pairing.Pairing{ID: pairID, SharedKey: "aabb", PeerCA: ca, PeerName: "Ana", PeerGateway: "https://ana.example.org"}}}
	r.known.accepted.Store(true)
	r.status.Store(online)
	r.agent = agenttest.Start(t, agentlink.KeysOf("aabb").Entrance, func() (net.Conn, error) { return net.Dial("tcp", server.Listener.Addr().String()) })
	before := agentlink.Address
	agentlink.Address = r.agent.Address
	r.Service = New(r.known, func() json.RawMessage {
		if value := r.status.Load().(string); value != "" {
			return json.RawMessage(value)
		}
		return nil
	}, func(context.Context) bool { return true })
	t.Cleanup(func() { server.CloseClientConnections(); server.Close(); agentlink.Address = before })
	return r
}
