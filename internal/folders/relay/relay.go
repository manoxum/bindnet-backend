// Package relay junta o programa deste computador ao do outro no. So leva bytes
// ja cifrados entre os dois: nao os consegue ler.
package relay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"sync"
	"time"
)

const (
	// TicketLife: quanto tempo o programa tem para vir buscar uma ligacao.
	TicketLife = 10 * time.Second
	// maxStreams por partilha e sentido: um programa usa uma; sobra para quem religa.
	maxStreams = 4
)

// Stream e uma ligacao entre os dois programas, por uma partilha.
type Stream struct {
	Folder, Pairing, Medium string
	// Incoming: foi o outro no que ligou.
	Incoming bool

	ctx   context.Context
	close context.CancelFunc
}

// waiting e uma ligacao a espera do programa deste computador, que a vem buscar
// com um bilhete de uma so vez.
type waiting struct {
	stream *Stream
	peer   io.ReadWriteCloser      // ja aberta (daqui para la)
	taken  chan io.ReadWriteCloser // por atender (de la para ca)
}

// Relay sao as ligacoes de todas as partilhas.
type Relay struct {
	mu      sync.Mutex
	waiting map[string]*waiting
	streams map[*Stream]struct{}
}

func New() *Relay {
	return &Relay{waiting: map[string]*waiting{}, streams: map[*Stream]struct{}{}}
}

// Begin regista uma ligacao: a partir daqui, Cut acaba com ela. Devolve false
// se ja houver demasiadas.
func (r *Relay) Begin(one *Stream) bool {
	one.ctx, one.close = context.WithCancel(context.Background())
	r.mu.Lock()
	defer r.mu.Unlock()
	same := 0
	for other := range r.streams {
		if other.Folder == one.Folder && other.Incoming == one.Incoming {
			same++
		}
	}
	if same < maxStreams {
		r.streams[one] = struct{}{}
	}
	return same < maxStreams
}

// Finish larga uma ligacao.
func (r *Relay) Finish(one *Stream) {
	one.close()
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.streams, one)
}

// Cut acaba ja com as ligacoes de uma partilha.
func (r *Relay) Cut(folder string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for one := range r.streams {
		if one.Folder == folder {
			one.close()
		}
	}
}

// Check acaba com as ligacoes que valid ja nao deixa passar.
func (r *Relay) Check(valid func(*Stream) bool) {
	r.mu.Lock()
	open := make([]*Stream, 0, len(r.streams))
	for one := range r.streams {
		open = append(open, one)
	}
	r.mu.Unlock()
	for _, one := range open {
		if !valid(one) {
			one.close()
		}
	}
}

func (r *Relay) park(w *waiting) string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	ticket := hex.EncodeToString(raw)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.waiting[ticket] = w
	return ticket
}

// take gasta um bilhete.
func (r *Relay) take(ticket string) *waiting {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := r.waiting[ticket]
	delete(r.waiting, ticket)
	return w
}

// Calls sao os bilhetes por atender, por partilha.
func (r *Relay) Calls() map[string]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	calls := map[string]string{}
	for ticket, w := range r.waiting {
		if w.taken != nil {
			calls[ticket] = w.stream.Folder
		}
	}
	return calls
}

// carry copia nos dois sentidos ate um lado fechar ou a partilha deixar de valer.
func (r *Relay) carry(one *Stream, agent, peer io.ReadWriteCloser) {
	defer r.Finish(one)
	defer context.AfterFunc(one.ctx, func() { agent.Close(); peer.Close() })()
	var both sync.WaitGroup
	for _, way := range [][2]io.ReadWriteCloser{{agent, peer}, {peer, agent}} {
		both.Go(func() { _, _ = io.Copy(way[0], way[1]); one.close() })
	}
	both.Wait()
	agent.Close()
	peer.Close()
}
