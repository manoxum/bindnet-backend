package meet

import (
	"context"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/meet/greet"
	"bindnet/backend/internal/pairing/meet/linklog"
	"bindnet/backend/internal/pairing/meet/notes"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/path"
	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/trace"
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

// accepted recebe uma ligacao que o outro lado abriu.
func (s *Service) accepted(conn *punch.Conn) {
	from := conn.Remote()
	if !s.known(from) && s.meetingAt(from) == nil && s.finder.Accept(conn) {
		return // um candidato da procura pelo ID, que se apresenta por passos
	}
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
	ok := expected && same < perPeer || !expected && strangers < maxStrangers && same < perAddress && s.arrivals.Allow(time.Now(), maxArrivals)
	s.mu.Unlock()
	if !ok {
		conn.Close()
		return
	}
	s.introduce(conn, false)
}

// introduce troca o que cada um diz de si e segue conforme o que ja houver entre os dois.
func (s *Service) introduce(conn *punch.Conn, dialed bool) {
	ctx, cancel := context.WithTimeout(context.Background(), greet.Wait)
	defer cancel()
	me, err := s.Identity(ctx)
	if err != nil {
		conn.Close()
		return
	}
	m := s.meetingAt(conn.Remote())
	mine := hello{Hello: s.says(me), Wants: m != nil}
	peer, err := greet.Exchange(ctx, conn, mine, dialed)
	if err != nil || peer.Fingerprint == me.Fingerprint {
		conn.Close()
		if err == nil && m != nil {
			s.change(m, func() { m.end(Failed, notes.ErrSelf.Error()) })
		}
		return
	}
	s.joined(conn, me.Fingerprint, peer, m, dialed)
}

// joined segue com quem ja se apresentou; own e o fingerprint deste no.
func (s *Service) joined(conn *punch.Conn, own string, peer hello, m *meeting, dialed bool) {
	l := &link{conn: conn, peer: peer, since: time.Now()}
	l.over = s.Ways.Reverse.Meet(peer.Hello, strings.ReplaceAll(model.NewID(), "-", ""), conn.Remote().String(), conn.Open, closer{conn})
	s.mu.Lock()
	s.links[l] = true
	s.mu.Unlock()
	about(l).Opened()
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
		if peer.Wants && own > peer.Fingerprint {
			m.end(Received, "")
		} else {
			m.end(Sending, "")
			go s.ask(l, m)
		}
	})
}

func (s *Service) ask(l *link, m *meeting) {
	m.log.Use(path.Direct(l.conn.Remote()))
	p, err := s.Issue(path.With(context.Background(), m.log), l.over.Name(), nil, m.terms)
	if err == nil && m.byID != "" && bindnetid.Of(p.PeerFingerprint) != m.byID {
		_ = s.End(context.Background(), p.ID)
		err = notes.ErrOtherID
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if m.PairingID = p.ID; err != nil {
		m.PairingID, m.State, m.Message = "", Failed, err.Error()
		return
	}
	m.State = Asked
}

// about e a ligacao l como o rasto a regista.
func about(l *link) linklog.Link {
	return linklog.Link{At: l.conn.Remote(), Name: l.peer.NodeName, Version: l.peer.Version, Phone: l.peer.Phone}
}

func closed(l *link) { trace.Report(about(l).Event("disconnected")) }

// unproven conta as ligacoes de quem ainda nao provou quem e.
func (s *Service) unproven() (count int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for l := range s.links {
		if l.wire == nil && l.phone == "" {
			count++
		}
	}
	return count
}
