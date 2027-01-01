// Package again volta a ligar a um no ja emparelhado que ficou sem ligacao direta.
package again

import (
	"context"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/meet/byid"
	"bindnet/backend/internal/pairing/punch"
)

// Depois de cair procura-se depressa; a seguir, o bastante para segurar a porta no NAT.
const (
	quickly  = 500 * time.Millisecond
	quickFor = 30 * time.Second // depois disto o mais certo e ter mudado de endereco
	findFor  = 2 * time.Minute
	slowly   = 5 * time.Second
	slowFor  = 10 * time.Minute
	restFor  = 5 * time.Minute
)

// Peer e o no a que se volta. At, vazio se so se alcancou pela malha, e o ultimo endereco.
type Peer struct {
	Fingerprint string
	At          netip.AddrPort
	Seek        func(ctx context.Context, at netip.AddrPort, every time.Duration) (*punch.Conn, error)
	Finder      *byid.Finder
	// Relays: serve tambem uma ligacao por outros nos; senao so uma direta.
	Relays func() bool
	Wants  func() bool
}

// Round da uma volta inteira: o ultimo endereco, depressa; se mudou, o ID (na rede publica e
// pela malha), sem deixar de bater devagar no endereco. met ja vem apresentada pelo ID.
func (p Peer) Round(ctx context.Context) (*punch.Conn, *byid.Met) {
	if conn := p.knock(ctx, quickly, quickFor); conn != nil {
		return conn, nil
	}
	if ctx.Err() != nil || !p.Wants() {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, slowFor)
	defer cancel()
	knocked, found := make(chan *punch.Conn, 1), make(chan *byid.Met, 1)
	go func() { knocked <- p.knock(ctx, slowly, slowFor) }()
	go func() {
		if p.Finder.On() {
			found <- p.find(ctx)
		} else {
			found <- nil
		}
	}()
	select {
	case conn := <-knocked:
		cancel()
		met := <-found
		if conn != nil && met != nil {
			met.Conn.Close()
			met = nil
		}
		return conn, met
	case met := <-found:
		if met == nil { // fica so o endereco
			return <-knocked, nil
		}
		cancel()
		if conn := <-knocked; conn != nil {
			conn.Close()
		}
		return nil, met
	}
}

func (p Peer) knock(ctx context.Context, every, during time.Duration) *punch.Conn {
	ctx, cancel := context.WithTimeout(ctx, during)
	defer cancel()
	if p.At.IsValid() {
		conn, _ := p.Seek(ctx, p.At, every)
		return conn
	}
	if every == slowly { // so se espera pela volta seguinte
		select {
		case <-ctx.Done():
		case <-time.After(restFor):
		}
	}
	return nil
}

func (p Peer) find(ctx context.Context) *byid.Met {
	ctx, cancel := context.WithTimeout(ctx, findFor)
	defer cancel()
	id := bindnetid.Of(p.Fingerprint)
	if !p.Relays() {
		if met, err := p.Finder.FindDirect(ctx, id); err == nil {
			return &met
		}
		return nil
	}
	if met, err := p.Finder.Find(ctx, id, nil); err == nil {
		return &met
	}
	return nil
}
