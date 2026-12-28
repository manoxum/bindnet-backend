package meshdirect

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/agentlink/agenttest"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/sealed/sealedtest"
	"bindnet/backend/internal/pairing/ways"
)

const (
	pairID = "11111111-2222-4333-8444-555555555555"
	online = `{"services":{"` + pairID + `":[{"kind":"p2p"}]}}`
)

// known faz de emparelhamentos deste no; os caminhos sao os verdadeiros.
type known struct {
	ways.Ways
	tunnels  pairing.Tunnels
	pair     pairing.Pairing
	accepted atomic.Bool
	revoked  atomic.Bool
	granted  atomic.Value
	dialed   atomic.Int32
	dial     func() (io.ReadWriteCloser, error)
}

func (k *known) Tunnels() *pairing.Tunnels { return &k.tunnels }

func (k *known) Live(context.Context) ([]pairing.Pairing, error) {
	return []pairing.Pairing{k.pair}, nil
}
func (k *known) LiveByID(_ context.Context, id string) (pairing.Pairing, error) {
	if id != k.pair.ID || k.revoked.Load() {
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
func (k *known) RefuseEnded(http.ResponseWriter, *http.Request, string, int) {}
func (k *known) Linked(string) bool                                          { return false }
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

type rig struct {
	*Service
	known  *known
	agent  *agenttest.Agent
	far    *httptest.Server
	status atomic.Value
}

// start liga este no, pelo agente, ao canal direto far do outro.
func start(t *testing.T, far http.HandlerFunc) *rig {
	authority := sealedtest.New(t)
	server := authority.Edge(t, false, far)
	r := &rig{far: server, known: &known{pair: pairing.Pairing{ID: pairID, SharedKey: "aabb", PeerCA: authority.PEM, PeerName: "Ana"}}}
	r.known.accepted.Store(true)
	r.status.Store(online)
	r.agent = agenttest.Start(t, agentlink.KeysOf("aabb").Entrance, func() (net.Conn, error) { return net.Dial("tcp", server.Listener.Addr().String()) })
	address, wait := agentlink.Address, introduceWait
	agentlink.Address, introduceWait = r.agent.Address, 0
	r.Service = New(r.known, func() json.RawMessage {
		if value := r.status.Load().(string); value != "" {
			return json.RawMessage(value)
		}
		return nil
	}, func(context.Context) bool { return true })
	r.known.Internet = r.Service.Dial
	t.Cleanup(func() { agentlink.Address, introduceWait = address, wait })
	return r
}

func (k *known) GrantedByGateway(context.Context, pairing.Pairing) ([]string, error) {
	granted, _ := k.granted.Load().([]string)
	return granted, nil
}
