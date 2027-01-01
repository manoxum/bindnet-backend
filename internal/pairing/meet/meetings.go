package meet

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
	"bindnet/backend/internal/pairing/meet/notes"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
)

const (
	patience = 5 * time.Minute
	knockFor = 500 * time.Millisecond
	// history: um encontro acabado ainda se mostra este tempo.
	history     = 10 * time.Minute
	maxMeetings = 4
)

// Start procura o Bindnet que mostra este endereco P2P e pede-lhe o emparelhamento.
func (s *Service) Start(ctx context.Context, address string, terms model.Terms) (View, error) {
	at, err := netip.ParseAddrPort(netaddr.NormalizeChannel(address))
	if err != nil || !at.Addr().Is4() {
		return View{}, notes.ErrNotP2P
	}
	if err := terms.Validate(); err != nil {
		return View{}, err
	}
	s.show()
	own, err := s.Look(ctx)
	if err != nil {
		return View{}, err
	}
	if own == at {
		return View{}, notes.ErrSelf
	}
	searching, cancel := context.WithTimeout(context.Background(), patience)
	m := &meeting{View: View{ID: model.NewID(), Address: at.String(), Own: own.String(), State: Seeking}, at: at, terms: terms, cancel: cancel}
	if own.Addr() == at.Addr() {
		m.Message = notes.SameNetwork
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	active := 0
	for id, one := range s.meetings {
		switch {
		case one.State == Seeking && one.at == at:
			one.end(Failed, "recomeçada")
			delete(s.meetings, id)
		case one.State == Seeking:
			active++
		case time.Since(one.ended) > history:
			delete(s.meetings, id)
		}
	}
	if active >= maxMeetings {
		cancel()
		return View{}, notes.ErrTooMany
	}
	s.meetings[m.ID] = m
	go s.search(searching, m)
	return m.View, nil
}

func (s *Service) search(ctx context.Context, m *meeting) {
	socket, server, err := s.open(ctx)
	if err == nil {
		go func() {
			if servers, err := s.Resolve(ctx, server); err == nil && socket.Changes(ctx, servers) {
				s.change(m, func() { m.Message = notes.Symmetric })
			}
		}()
		conn, failed := socket.Seek(ctx, m.at, func() time.Duration { return knockFor })
		if failed == nil {
			s.introduce(conn, true)
			return
		}
		err = failed
	}
	s.change(m, func() {
		if errors.Is(err, context.DeadlineExceeded) {
			if text := notes.ErrSilence; m.Message == notes.Symmetric {
				m.end(Failed, text+". Além disso, "+notes.Symmetric)
			} else {
				m.end(Failed, text)
			}
		} else {
			m.end(Failed, err.Error())
		}
	})
}

// change muda um encontro que ainda procura.
func (s *Service) change(m *meeting, what func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m.State == Seeking {
		what()
	}
}

// Meeting e um encontro pelo numero dele.
func (s *Service) Meeting(id string) (View, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.meetings[id]
	if m == nil {
		return View{}, false
	}
	if m.State == Seeking {
		s.shown = time.Now()
		if s.own.IsValid() {
			m.Own = s.own.String()
		}
	}
	return m.View, true
}

// Cancel deixa de procurar; o pedido que ja seguiu cancela-se como os outros.
func (s *Service) Cancel(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.meetings[id]; m != nil {
		m.cancel()
		delete(s.meetings, id)
	}
}

func listen(port int) (net.PacketConn, error) {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
	if err != nil && port != 0 {
		conn, err = net.ListenUDP("udp4", nil)
	}
	return conn, err
}

func (s *Service) show() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shown = time.Now()
}

// expects: quem pede desse IP, ou com o ID procurado, e quem se esperava.
func (m *meeting) expects(at netip.Addr, fingerprint string) bool {
	return at.IsValid() && m.at.Addr() == at || m.byID != "" && m.byID == bindnetid.Of(fingerprint)
}
