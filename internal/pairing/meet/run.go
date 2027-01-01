package meet

import (
	"context"
	"errors"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/meet/byid"
	"bindnet/backend/internal/pairing/punch"
)

// defaults preenche o que so os testes mudam.
func (s *Service) defaults() {
	s.ready.Do(func() {
		if s.Listen == nil {
			s.Listen = punch.Listen
		}
		if s.Resolve == nil {
			s.Resolve = punch.Servers
		}
		s.finder = s.newFinder()
		if s.Tune != nil {
			s.Tune(s.finder)
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		s.meetings, s.links, s.seeking = map[string]*meeting{}, map[*link]bool{}, map[string]context.CancelFunc{}
	})
}

// Run volta a ligar aos nos emparelhados assim e fecha o socket quando ninguem precisa.
func (s *Service) Run(ctx context.Context) {
	s.defaults()
	s.restore(ctx)
	defer s.stop()
	defer s.finder.Sync(ctx, false)
	var asked, refreshed, loaded, poked time.Time
	for {
		if time.Since(loaded) > reload {
			loaded = time.Now()
			s.loadPhones(ctx)
			s.finder.Sync(ctx, byid.Enabled(ctx, s.DB))
		}
		if s.needed() {
			if time.Since(asked) > serverAt {
				asked = time.Now()
				if server, err := s.Server(ctx); err == nil && s.changed(server) {
					s.stop()
				}
			}
			s.reopen(ctx)
			if time.Since(poked) > pokeEach {
				poked = time.Now()
				s.pokePhones()
			}
			if time.Since(refreshed) > refresh {
				refreshed = time.Now()
				go func() { _, _ = s.Look(ctx) }()
			}
		} else {
			s.rest()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(lookEach):
		}
	}
}

func (s *Service) needed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.finder.On() || time.Since(s.shown) < shownFor || s.waiting() || s.searching() || len(s.links) > 0 || len(s.kept.Peers) > 0 || s.phones.Showing() || s.phones.Any()
}

// rest fecha o socket, se entretanto ninguem o voltou a querer.
func (s *Service) rest() {
	s.opening.Lock()
	defer s.opening.Unlock()
	if !s.needed() {
		s.stop()
	}
}

// changed: o servidor ja nao e o do socket (ou a internet direta desligou-se).
func (s *Service) changed(server string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.socket != nil && (server == "" || server != s.server)
}

// stop fecha o socket e tudo o que ia por ele.
func (s *Service) stop() {
	s.mu.Lock()
	socket := s.socket
	s.socket, s.own = nil, netip.AddrPort{}
	for l := range s.links {
		go l.conn.Close()
	}
	for _, m := range s.meetings {
		if m.State == Seeking {
			m.end(Failed, "a procura parou: a «Internet direta» mudou ou foi desligada")
		}
	}
	for id, cancel := range s.seeking {
		cancel()
		delete(s.seeking, id)
	}
	s.mu.Unlock()
	if socket != nil {
		socket.Close()
	}
}

// Address e o endereco e a porta por onde a internet ve este computador, e onde ele atende
// enquanto alguem o estiver a ver. "" com a internet direta desligada.
func (s *Service) Address(ctx context.Context) (string, error) {
	s.show()
	own, err := s.Look(ctx)
	if errors.Is(err, ErrOff) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return own.String(), nil
}

// listening: o endereco esta a vista de alguem, ou anda-se a procura de um no.
func (s *Service) listening() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return time.Since(s.shown) < shownFor || s.waiting() || s.phones.Showing()
}

// waiting: alguem espera por um encontro num endereco colado; com s.mu. Procurar pelo ID
// nao abre a porta a estranhos.
func (s *Service) waiting() bool {
	for _, m := range s.meetings {
		if m.State == Seeking && m.byID == "" {
			return true
		}
	}
	return false
}
