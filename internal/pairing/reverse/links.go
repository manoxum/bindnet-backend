package reverse

import (
	"context"
	"io"
	"net"
	"net/http"
	"sync/atomic"
	"time"
)

const (
	// maxLinks e perSource: anunciar-se nao pede prova nenhuma, por isso ha pouco lugar.
	maxLinks  = 16
	perSource = 2
)

// Hello e o que um no diz de si ao anunciar-se. Nada disto esta provado.
type Hello struct {
	Fingerprint   string `json:"fingerprint"`
	NodeName      string `json:"nodeName"`
	Version       string `json:"version,omitempty"`
	MinCompatible string `json:"minCompatible,omitempty"`
}

// Link e o anuncio de um no: por ele so passam pedidos a API de emparelhamento dele.
type Link struct {
	Hello
	Source string // endereco de onde veio, visto pelo nginx
	// asked e o emparelhamento por concluir a que serve; vazio num anuncio.
	asked string
	// met e o nome de uma ligacao pela internet direta (ver met.go).
	met    string
	stream io.Closer
	used   atomic.Bool
	over   *http.Transport
	done   chan struct{}
}

// Done fecha-se quando a ligacao acaba.
func (l *Link) Done() <-chan struct{} { return l.done }

// RoundTrip leva um pedido ao no que se anunciou, um de cada vez.
func (l *Link) RoundTrip(r *http.Request) (*http.Response, error) { return l.over.RoundTrip(r) }

// Close acaba o anuncio.
func (l *Link) Close() { _ = l.stream.Close() }

type ending struct {
	net.Conn
	link *Link
	hub  *Hub
}

// Close: o cliente HTTP larga a ligacao quando ela falha, e nao ha outra.
func (e ending) Close() error {
	e.hub.drop(e.link)
	return e.Conn.Close()
}

// Announce guarda um anuncio. Quem volta do mesmo endereco substitui o seu; de outro
// endereco nao se tira o lugar a quem la esta. false: nao ha lugar.
func (h *Hub) Announce(hello Hello, source string, stream net.Conn) (*Link, bool) {
	return h.keep(&Link{Hello: hello, Source: source, stream: stream, done: make(chan struct{})}, stream)
}

// Answer guarda a ligacao por onde se responde ao pedido asked: quem a abriu conhece o
// numero dele, que so os dois sabem. A mais recente vale; nao aparece na busca.
func (h *Hub) Answer(asked string, hello Hello, stream net.Conn) *Link {
	l, _ := h.keep(&Link{Hello: hello, asked: asked, stream: stream, done: make(chan struct{})}, stream)
	return l
}

// Name e o nome do canal desta ligacao.
func (l *Link) Name() string {
	if l.met != "" {
		return l.met
	}
	if l.asked != "" {
		return Channel(l.asked)
	}
	return Channel(l.Fingerprint)
}

func (h *Hub) keep(l *Link, stream net.Conn) (*Link, bool) {
	l.over = &http.Transport{MaxConnsPerHost: 1, DisableCompression: true, ResponseHeaderTimeout: 10 * time.Second,
		DialContext: func(context.Context, string, string) (net.Conn, error) {
			if l.used.Swap(true) {
				return nil, ErrNone
			}
			return ending{stream, l, h}, nil
		}}
	name := l.Name()
	h.mu.Lock()
	defer h.mu.Unlock()
	old, same, shown := h.links[name], 0, 0
	for _, one := range h.links {
		if one.asked != "" || one.met != "" {
			continue
		}
		if shown++; one.Source == l.Source {
			same++
		}
	}
	switch {
	case old != nil && old.Source != l.Source:
		return nil, false
	case old == nil && l.asked == "" && (shown >= maxLinks || same >= perSource):
		return nil, false
	case old != nil:
		go old.Close()
		close(old.done)
	}
	if h.links == nil {
		h.links = map[string]*Link{}
	}
	h.links[name] = l
	return l, true
}

func (h *Hub) drop(l *Link) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if name := l.Name(); h.links[name] == l {
		delete(h.links, name)
		close(l.done)
	}
}

// End acaba um anuncio.
func (l *Link) End(h *Hub) { h.drop(l); l.Close() }

// Links sao os nos que se anunciam agora.
func (h *Hub) Links() []*Link {
	h.mu.Lock()
	defer h.mu.Unlock()
	found := make([]*Link, 0, len(h.links))
	for _, l := range h.links {
		if l.asked == "" && l.met == "" {
			found = append(found, l)
		}
	}
	return found
}
