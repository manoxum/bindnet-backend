// Package byid encontra, pela DHT publica, o Bindnet de um ID fora da rede local, e fura o
// NAT dos dois (docs/SoT/find-by-id.md). Quem le a DHT sao estranhos: nada do que de la
// vem vale sem limites, e nada se diz de si antes de o outro dar o ID pedido.
package byid

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/dht"
	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/reverse"
)

const (
	watchEach    = 10 * time.Second
	announceEach = 10 * time.Minute
	searchEach   = 10 * time.Second
	settle       = 6 * time.Second // espera por uma resposta que contradiga a primeira
)

// Seeker e o socket do punch.
type Seeker interface {
	Seek(ctx context.Context, to netip.AddrPort, every func() time.Duration) (*punch.Conn, error)
}

// Met e uma ligacao ja apresentada.
type Met struct {
	Conn      *punch.Conn
	Peer      reverse.Hello
	Dialed    bool
	Searching bool // fui eu que procurei o ID
	Both      bool // e o outro tambem procurava este
}

// Finder preenche-se antes de usar. So os ensaios mudam Listen, Bootstrap e os tempos.
type Finder struct {
	// Me e o que este no diz de si.
	Me func(context.Context) (reverse.Hello, error)
	// Punch da o socket do punch e a porta por onde a internet o ve.
	Punch func(context.Context) (Seeker, netip.AddrPort, error)
	Met   func(Met) // recebe as ligacoes de quem procurou o ID deste no

	Listen                              func() (net.PacketConn, error)
	Bootstrap                           func(context.Context) []netip.AddrPort
	WatchEach, SearchEach, Settle, Span time.Duration

	mu       sync.Mutex
	client   *dht.Client
	stop     context.CancelFunc // o que vigia as batidas; nil desligado
	searches map[*search]bool
	table    table
}

func (f *Finder) defaults() { // com f.mu
	if f.Listen == nil {
		f.Listen = func() (net.PacketConn, error) { return net.ListenUDP("udp4", nil) }
		f.Bootstrap = resolve
	}
	if f.WatchEach == 0 {
		f.WatchEach, f.SearchEach, f.Settle, f.Span = watchEach, searchEach, settle, span
	}
	if f.searches == nil {
		f.searches = map[*search]bool{}
	}
}

func (f *Finder) dht() (*dht.Client, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.defaults()
	if f.client == nil {
		conn, err := f.Listen()
		if err != nil {
			return nil, err
		}
		f.client = dht.New(conn)
	}
	return f.client, nil
}

// Sync liga ou desliga o que responde a quem procura o ID deste no.
func (f *Finder) Sync(ctx context.Context, on bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.defaults()
	switch {
	case on && f.stop == nil:
		watching, cancel := context.WithCancel(ctx)
		f.stop = cancel
		go f.watch(watching)
	case !on && f.stop != nil:
		f.stop()
		f.stop = nil
		f.table.drop(nil)
		if f.client != nil && len(f.searches) == 0 {
			f.client.Close()
			f.client = nil
		}
	}
}

// On: este no esta a atender quem o procura pelo ID.
func (f *Finder) On() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.stop != nil
}

// lookup le quem esta sob key e, com port, anuncia-se la.
func (f *Finder) lookup(ctx context.Context, key dht.Hash, port uint16) ([]netip.AddrPort, error) {
	if err := ctx.Err(); err != nil { // desligado entretanto: nao reabrir o socket
		return nil, err
	}
	client, err := f.dht()
	if err != nil {
		return nil, err
	}
	return client.Lookup(ctx, f.Bootstrap(ctx), key, port)
}

// watch publica a presenca deste no e bate a quem o procura.
func (f *Finder) watch(ctx context.Context) {
	var announced time.Time
	var said netip.AddrPort
	for {
		me, err := f.Me(ctx)
		socket, own, failed := f.Punch(ctx)
		if err == nil && failed == nil {
			presence, knocks := keys(bindnetid.Of(me.Fingerprint))
			if own != said || time.Since(announced) > announceEach {
				if _, err := f.lookup(ctx, presence, own.Port()); err == nil {
					announced, said = time.Now(), own
				}
			}
			if peers, err := f.lookup(ctx, knocks, 0); err == nil {
				f.chase(ctx, socket, own, peers, nil)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(f.WatchEach):
		}
	}
}
