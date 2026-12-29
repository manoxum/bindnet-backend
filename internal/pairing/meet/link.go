package meet

import (
	"context"
	"log"
	"net/netip"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/reverse"
)

const (
	// Quem chega sem ser esperado nao prova nada: ha pouco lugar e pouco tempo.
	maxStrangers = 8
	perAddress   = 2
	perPeer      = 4  // por provar, do endereco de quem se espera
	maxArrivals  = 20 // por minuto
)

// link e uma ligacao direta aberta.
type link struct {
	conn  *punch.Conn
	peer  hello
	since time.Time
	over  *reverse.Link
	wire  *reverse.Wire // depois de provado quem la esta
	id    string        // o emparelhamento provado
	phone string        // o do telefone que assinou a batida ou um pedido
}

type pace struct {
	from time.Time
	used int
}

func (p *pace) allow(now time.Time, most int) bool {
	if now.Sub(p.from) >= time.Minute {
		p.from, p.used = now, 0
	}
	p.used++
	return p.used <= most
}

// accepted recebe uma ligacao que o outro lado abriu.
func (s *Service) accepted(conn *punch.Conn) {
	from := conn.Remote()
	expected := s.known(from) || s.meetingAt(from) != nil
	s.mu.Lock()
	strangers, same := 0, 0
	for l := range s.links {
		if l.wire == nil && l.phone == "" {
			if strangers++; l.conn.Remote().Addr() == from.Addr() {
				same++
			}
		}
	}
	ok := expected && same < perPeer || !expected && strangers < maxStrangers && same < perAddress && s.arrivals.allow(time.Now(), maxArrivals)
	s.mu.Unlock()
	if !ok {
		conn.Close()
		return
	}
	s.introduce(conn, false)
}

// introduce troca o que cada um diz de si e segue conforme o que ja houver entre os dois.
func (s *Service) introduce(conn *punch.Conn, dialed bool) {
	ctx, cancel := context.WithTimeout(context.Background(), helloWait)
	defer cancel()
	me, err := s.Identity(ctx)
	if err != nil {
		conn.Close()
		return
	}
	m := s.meetingAt(conn.Remote())
	mine := hello{Hello: reverse.Hello{Fingerprint: me.Fingerprint, NodeName: me.NodeName, Version: s.Behind.Version, MinCompatible: s.Behind.MinCompatible}, Wants: m != nil}
	peer, err := exchange(ctx, conn, mine, dialed)
	if err != nil || peer.Fingerprint == me.Fingerprint {
		conn.Close()
		if err == nil && m != nil {
			s.change(m, func() { m.end(Failed, errSelf.Error()) })
		}
		return
	}
	l := &link{conn: conn, peer: peer, since: time.Now()}
	l.over = s.Ways.Reverse.Meet(peer.Hello, strings.ReplaceAll(model.NewID(), "-", ""), conn.Remote().String(), conn.Open, closer{conn})
	s.mu.Lock()
	s.links[l] = true
	s.mu.Unlock()
	log.Printf("[backend] ligacao direta com %s em %s", peer.NodeName, conn.Remote())
	if !dialed {
		s.phoneLink(l, s.phones.At(conn.Remote()))
	}
	go s.serve(l)
	go s.tend(l)
	if peer.Phone && m != nil {
		s.change(m, func() { m.PeerName, m.Message = peer.NodeName, phoneWaits })
		return
	}
	if m == nil || s.paired(context.Background(), peer.Fingerprint) {
		return // emparelhados: tend prova-o e diz como correu
	}
	s.change(m, func() {
		m.PeerName = peer.NodeName
		// Pediram os dois: segue um so pedido, sempre o do mesmo lado.
		if peer.Wants && me.Fingerprint > peer.Fingerprint {
			m.end(Received, "")
		} else {
			m.end(Sending, "")
			go s.ask(l, m)
		}
	})
}

func (s *Service) ask(l *link, m *meeting) {
	p, err := s.Issue(context.Background(), l.over.Name(), nil, m.terms)
	s.mu.Lock()
	defer s.mu.Unlock()
	if m.PairingID = p.ID; err != nil {
		m.PairingID, m.State, m.Message = "", Failed, err.Error()
		return
	}
	m.State = Asked
}

// meetingAt e a procura deste endereco. Um NAT que muda de porta mostra outra: vale entao a
// unica procura desse IP.
func (s *Service) meetingAt(from netip.AddrPort) *meeting {
	s.mu.Lock()
	defer s.mu.Unlock()
	var same []*meeting
	for _, m := range s.meetings {
		if m.State != Seeking {
			continue
		}
		if m.at == from {
			return m
		}
		if m.at.Addr() == from.Addr() {
			same = append(same, m)
		}
	}
	if len(same) == 1 {
		return same[0]
	}
	return nil
}
