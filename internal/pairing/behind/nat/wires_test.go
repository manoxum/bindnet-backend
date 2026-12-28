package nat

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"

	"bindnet/backend/internal/pairing/reach"
)

// wires e a rede dos ensaios: que servidor atende em cada endereco. Fechada, nada chega a
// mais lado nenhum; aberta, so ha este computador.
var wires struct {
	servers sync.Map
	closed  atomic.Bool
}

func init() {
	reach.Dial = func(ctx context.Context, network, address string) (net.Conn, error) {
		if server, ok := wires.servers.Load(address); ok {
			return (&net.Dialer{}).DialContext(ctx, network, server.(string))
		}
		if host, _, _ := net.SplitHostPort(address); wires.closed.Load() || host != "127.0.0.1" {
			return nil, errors.New("ninguem em " + address)
		}
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
}

func wire(t *testing.T, address, server string) {
	wires.servers.Store(address, server)
	wires.closed.Store(true)
	t.Cleanup(func() { wires.servers.Delete(address); wires.closed.Store(false) })
}
