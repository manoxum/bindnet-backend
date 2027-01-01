package reverse

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"time"
)

// metConns: pedidos ao mesmo tempo por uma ligacao pela internet direta.
const metConns = 4

// Meet guarda a ligacao pela internet direta a um no por emparelhar: serve para o mesmo
// que um anuncio, mas nao aparece na busca, e o nome e so dela: ninguem lho ocupa dizendo
// ser o mesmo no. open abre um fio por ela.
func (h *Hub) Meet(hello Hello, name, source string, open func(context.Context) (net.Conn, error), all io.Closer) *Link {
	l := &Link{Hello: hello, Source: source, met: Channel(name), stream: all, done: make(chan struct{})}
	l.over = &http.Transport{MaxConnsPerHost: metConns, DisableCompression: true, ResponseHeaderTimeout: 10 * time.Second, IdleConnTimeout: 30 * time.Second,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return open(ctx) }}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.links == nil {
		h.links = map[string]*Link{}
	}
	h.links[l.met] = l
	return l
}

// Asked faz de l o caminho para responder ao pedido id, que chegou por ela.
func (h *Hub) Asked(id string, l *Link) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.links[Channel(id)] = l
}

// Part esquece l e os pedidos que chegaram por ela.
func (h *Hub) Part(l *Link) {
	l.over.CloseIdleConnections()
	h.mu.Lock()
	defer h.mu.Unlock()
	for name, one := range h.links {
		if one == l {
			delete(h.links, name)
		}
	}
}

// Wire e uma ligacao que fica aberta ate um no emparelhado e leva os fios que se quiser,
// sem ninguem esperar pela seguinte.
type Wire struct {
	Open func(context.Context) (io.ReadWriteCloser, error)
	// End acaba-a: o emparelhamento ja nao vale.
	End func()
	// Last: passa por outros nos; os caminhos proprios ate ele vao a frente.
	Last bool
}

// Last diz se o que ha por medium e uma ligacao dessas.
func (h *Hub) Last(id, medium string) bool {
	w := h.wire(lane{id, medium})
	return w != nil && w.Last
}

// Bind passa a usar w ate ao no do emparelhamento id. A anterior deixa de contar.
func (h *Hub) Bind(id, medium string, w *Wire) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.wires == nil {
		h.wires = map[lane]*Wire{}
	}
	h.wires[lane{id, medium}] = w
	delete(h.rests, lane{id, medium})
}

// Unbind esquece w; false se ja la esta outra.
func (h *Hub) Unbind(id, medium string, w *Wire) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	at := lane{id, medium}
	if h.wires[at] != w {
		return false
	}
	delete(h.wires, at)
	return true
}

// tired: um fio que nao abriu fica este tempo para o fim, em vez de cada pedido esperar
// por ele. Uma ligacao morta demora a dar-se por isso.
const tired = 30 * time.Second

// Miss lembra que por aqui nao houve resposta.
func (h *Hub) Miss(id, medium string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	at := lane{id, medium}
	if h.wires[at] == nil {
		return // as ligacoes em espera gastam-se: a seguinte pode servir
	}
	if h.rests == nil {
		h.rests = map[lane]time.Time{}
	}
	h.rests[at] = time.Now()
}

// Resting diz se o fio falhou ha pouco: so se tenta quando nada mais servir.
func (h *Hub) Resting(id, medium string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	at := lane{id, medium}
	return h.wires[at] != nil && time.Since(h.rests[at]) < tired
}

func (h *Hub) through(ctx context.Context, at lane, w *Wire) (io.ReadWriteCloser, error) {
	stream, err := w.Open(ctx)
	switch {
	case err == nil:
		h.mu.Lock()
		delete(h.rests, at)
		h.mu.Unlock()
	case ctx.Err() == nil || errors.Is(ctx.Err(), context.DeadlineExceeded):
		h.Miss(at.id, at.medium)
	}
	return stream, err
}

func (h *Hub) wire(at lane) *Wire {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.wires[at]
}

// Keep fecha as que esperam de quem ja nao tem emparelhamento.
func (h *Hub) Keep(live func(id string) bool) {
	h.end(func(at lane) bool { return !live(at.id) })
	h.mu.Lock()
	defer h.mu.Unlock()
	for at, w := range h.wires {
		if !live(at.id) {
			delete(h.wires, at)
			delete(h.rests, at)
			go w.End()
		}
	}
}
