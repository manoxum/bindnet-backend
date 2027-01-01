// Package byid encontra, pela DHT publica, o Bindnet de um ID fora da rede local, e fura o
// NAT dos dois (docs/SoT/find-by-id.md). Quem le a DHT sao estranhos: nada do que de la
// vem vale sem limites, e nada se diz de si antes de o outro dar o ID pedido.
package byid

import (
	"context"
	"io"
	"net"
	"net/netip"
	"sync"
	"time"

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
	Again(ctx context.Context, to netip.AddrPort, every func() time.Duration) (*punch.Conn, error)
	Answer(ctx context.Context, to netip.AddrPort, every func() time.Duration) (*punch.Conn, error)
	Introduced(ctx context.Context, to netip.AddrPort, every func() time.Duration) (*punch.Conn, error)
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
	// Via procura o ID pelos nos ja emparelhados (ver meet/via); nil sem eles. relays: o fio
	// pode levar a ligacao. Se foi ate ao proprio por um caminho que ja se tem, nao ganha nada.
	Via func(ctx context.Context, id string, own netip.AddrPort) (stream io.ReadWriteCloser, at netip.AddrPort, relays bool, err error)

	Listen                              func() (net.PacketConn, error)
	Bootstrap                           func(context.Context) []netip.AddrPort
	WatchEach, SearchEach, Settle, Span time.Duration
	DirectFirst                         time.Duration // quanto se segura o fio da malha para uma direta

	mu       sync.Mutex
	client   *dht.Client
	stop     context.CancelFunc // o que vigia as batidas; nil desligado
	searches map[*search]bool
	table    table
}

func (f *Finder) defaults() { // com f.mu
	if f.Listen == nil {
		f.Listen = func() (net.PacketConn, error) { return net.ListenUDP("udp4", nil) }
		f.Bootstrap = dht.Bootstrap
	}
	if f.WatchEach == 0 {
		f.WatchEach, f.SearchEach, f.Settle, f.Span = watchEach, searchEach, settle, span
	}
	if f.DirectFirst == 0 {
		f.DirectFirst = directFirst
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
func (f *Finder) lookup(ctx context.Context, key dht.Hash, port uint16) (dht.Result, error) {
	if err := ctx.Err(); err != nil { // desligado entretanto: nao reabrir o socket
		return dht.Result{}, err
	}
	client, err := f.dht()
	if err != nil {
		return dht.Result{}, err
	}
	return client.Lookup(ctx, f.Bootstrap(ctx), key, port)
}
