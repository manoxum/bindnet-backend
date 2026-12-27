package edge

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"bindnet/backend/internal/meshdirect"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/ways"
)

// user faz de emparelhamentos de A: com B e, diretamente, com C. Os caminhos ate
// eles sao os verdadeiros.
type user struct {
	meshdirect.Pairings
	ways  ways.Ways
	pairs map[string]pairing.Pairing
}

func (u *user) LiveByID(_ context.Context, id string) (pairing.Pairing, error) {
	if p, ok := u.pairs[id]; ok {
		return p, nil
	}
	return pairing.Pairing{}, pairing.ErrNotLive
}

func (u *user) DirectServices(context.Context) (map[string]bool, error) { return nil, nil }

func (u *user) Carry(p pairing.Pairing, host string, r *http.Request) (*http.Response, error) {
	return u.ways.Carry(p, host, r)
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// asA monta o backend de A e devolve tambem o emparelhamento com C, que e o mesmo
// que B usa.
func asA(t *testing.T, dir string) (*meshdirect.Service, pairing.Pairing) {
	netaddr.IsHostOwn = func(net.IP) bool { return false } // os tres correm aqui
	t.Cleanup(func() { netaddr.IsHostOwn = netaddr.HostOwnIP })
	with := func(id, ip, ca string) pairing.Pairing {
		return pairing.Pairing{ID: id, State: "active", SharedKey: key, PeerCA: read(t, dir, ca), Channels: []string{ip + ":443"}}
	}
	c := with(idBC, ipC, "ca-c.pem")
	known := &user{pairs: map[string]pairing.Pairing{idAB: with(idAB, ipB, "ca-b.pem"), idBC: c}}
	return meshdirect.New(known, func() json.RawMessage { return nil }, nil), c
}
