package byid

import (
	"context"
	"io"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/punch"
)

const (
	// directFirst: quando so serve uma ligacao direta, o fio da malha fica aberto este tempo,
	// que e enquanto o outro lado tambem bate. Os que aceitam a malha nao esperam por isto.
	directFirst = 20 * time.Second
	askEach     = 30 * time.Second
	overWait    = time.Minute
)

// seek bate com a insistencia que o caso merece: pedido por alguem, um par perdido, ou um estranho.
func (s *search) seek(socket Seeker) func(context.Context, netip.AddrPort, func() time.Duration) (*punch.Conn, error) {
	switch {
	case s == nil:
		return socket.Answer
	case s.report == nil:
		return socket.Again
	}
	return socket.Seek
}

// across procura o ID pelos nos ja emparelhados, ao mesmo tempo que hunt o procura na rede
// publica. Os dois enderecos trocam-se pela malha, e por isso serve mesmo sem a DHT.
func (f *Finder) across(s *search) {
	path.From(s.ctx).Begin(path.Mesh)
	for s.ctx.Err() == nil {
		if f.cross(s) {
			return
		}
		select {
		case <-s.ctx.Done():
		case <-time.After(askEach):
		}
	}
}

// cross faz uma tentativa; true se ja ha uma ligacao apresentada pela malha.
func (f *Finder) cross(s *search) bool {
	socket, own, err := f.Punch(s.ctx)
	if err != nil { // sem UDP para fora ainda se chega la pelos outros
		socket, own = nil, netip.AddrPort{}
	}
	stream, at, relays, err := f.Via(s.ctx, s.id, own)
	if err != nil {
		path.From(s.ctx).End(path.Mesh, path.Absent)
		return false
	}
	trace("a malha conhece o ID procurado")
	f.reach(s, across)
	if socket != nil && at.IsValid() {
		f.chase(s.ctx, socket, own, []netip.AddrPort{at}, s)
	}
	if s.direct || !relays { // so se queriam trocar os enderecos
		if socket != nil && at.IsValid() {
			select {
			case <-s.ctx.Done():
			case <-time.After(f.DirectFirst):
			}
		}
		stream.Close()
		return false
	}
	ctx, cancel := context.WithTimeout(s.ctx, overWait)
	defer cancel()
	conn, err := punch.Over(ctx, stream, true)
	if err != nil {
		trace("a ligação pela malha falhou: %v", err)
		return false
	}
	trace("ligado pela malha")
	f.present(conn, s, true)
	return true
}

// Called atende quem procurou este no pela malha: bate-lhe a porta e espera pela ligacao que
// ele abrir pelo mesmo fio, se a direta nao se fizer.
func (f *Finder) Called(stream io.ReadWriteCloser, at netip.AddrPort) {
	ctx, cancel := context.WithTimeout(context.Background(), overWait)
	defer cancel()
	if socket, own, err := f.Punch(ctx); err == nil && at.IsValid() {
		// Sem ctx: continua a bater depois de a malha servir, ate Span.
		f.chase(context.Background(), introduced{socket}, own, []netip.AddrPort{at}, nil)
	}
	if conn, err := punch.Over(ctx, stream, false); err == nil {
		f.present(conn, nil, false)
	}
}

// introduced: o endereco veio de um no emparelhado, e nao de estranhos na rede publica.
type introduced struct{ Seeker }

func (i introduced) Answer(ctx context.Context, to netip.AddrPort, every func() time.Duration) (*punch.Conn, error) {
	return i.Introduced(ctx, to, every)
}

func (s *search) say(to step) {
	if s.report != nil {
		s.report(steps[to])
	}
}

// offer e um candidato que ja deu o ID pedido, a espera de se saber se e o unico.
type offer struct {
	conn        *punch.Conn
	fingerprint string
	take        chan bool // true: apresenta-te; false: larga
	told        chan *Met
}

// late fecha quem se apresentou ja depois de se desistir.
func (o *offer) late() {
	if met := <-o.told; met != nil {
		met.Conn.Close()
	}
}
