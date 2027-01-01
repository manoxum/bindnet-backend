package meet

import (
	"context"
	"maps"
	"net/netip"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/meet/again"
	"bindnet/backend/internal/pairing/meet/keeping"
	"bindnet/backend/internal/pairing/meet/rules"
	"bindnet/backend/internal/pairing/punch"
	"bindnet/backend/internal/pairing/store"
)

type kept = keeping.Kept

func (s *Service) restore(ctx context.Context) {
	if saved, ok := keeping.Load(ctx, s.DB); ok {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.kept = saved
	}
}

// save grava o que mudou; com change a falso nada se escreve.
func (s *Service) save(change func(*kept) bool) {
	s.mu.Lock()
	next := s.kept.Copy()
	if s.socket != nil {
		next.Port = s.socket.Port()
	}
	if !change(&next) {
		s.mu.Unlock()
		return
	}
	s.kept = next
	s.mu.Unlock()
	keeping.Save(s.DB, next)
}

func (s *Service) keep(id string, at netip.AddrPort) {
	s.save(func(k *kept) bool {
		old, known := k.Peers[id]
		if !at.IsValid() { // pela malha: lembra-se o no, sem perder o ultimo endereco dele
			at = old
		}
		same := known && old == at && k.Port == s.kept.Port
		k.Peers[id] = at
		return !same
	})
}

// known: ultimo endereco de um no emparelhado, ou telefone que acabou de o assinar.
func (s *Service) known(at netip.AddrPort) bool {
	if s.phones.At(at) != "" {
		return true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, one := range s.kept.Peers {
		if one == at {
			return true
		}
	}
	return false
}

// reopen procura os nos guardados que agora nao tem ligacao, e esquece os que ja nao estao
// emparelhados. Um revogado so se esquece depois de o saber: sem gateway, este e o unico
// caminho ate ele.
func (s *Service) reopen(ctx context.Context) {
	s.mu.Lock()
	peers := maps.Clone(s.kept.Peers)
	s.mu.Unlock()
	if len(peers) == 0 {
		return
	}
	all, err := store.List(ctx, s.DB)
	if err != nil {
		return
	}
	ids := map[string]bool{}
	for _, p := range all {
		if p.Live(time.Now()) || owes(p) {
			ids[p.ID] = true
		}
	}
	s.save(func(k *kept) bool {
		before := len(k.Peers)
		maps.DeleteFunc(k.Peers, func(id string, _ netip.AddrPort) bool { return !ids[id] })
		return len(k.Peers) != before
	})
	for id, at := range peers {
		wanted := ids[id] && s.wants(ctx, id) && !s.near(at)
		s.mu.Lock()
		stop := s.seeking[id]
		switch {
		case !wanted && stop != nil:
			stop()
			delete(s.seeking, id)
		case wanted && stop == nil:
			searching, cancel := context.WithCancel(ctx)
			s.seeking[id] = cancel
			go s.again(searching, id, at)
		}
		s.mu.Unlock()
	}
}

// wants: este no ainda nao tem a melhor ligacao que o dono aceita com id. A que passa por
// outros nos serve, mas continua-se a tentar uma direta.
func (s *Service) wants(ctx context.Context, id string) bool {
	if rules.Accepts(ctx, s.DB, id, media.P2P) {
		return !s.Direct(id)
	}
	return rules.Accepts(ctx, s.DB, id, media.Gateway) && !s.Up(id)
}

func (s *Service) again(ctx context.Context, id string, at netip.AddrPort) {
	if p, err := store.Get(ctx, s.DB, id); err == nil {
		peer := again.Peer{Fingerprint: p.PeerFingerprint, At: at, Finder: s.finder, Seek: s.seekAt,
			Relays: func() bool { return !s.Up(id) }, Wants: func() bool { return s.wants(ctx, id) }}
		if conn, met := peer.Round(ctx); conn != nil {
			s.introduce(conn, true)
		} else if met != nil { // quem respondeu ainda tem de se provar (tend)
			s.joined(met.Conn, "", hello{Hello: met.Peer}, nil, met.Dialed)
		}
	}
	select { // deixa a ligacao provar-se antes de voltar a procurar
	case <-ctx.Done():
		return
	case <-time.After(upgradeWait):
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() == nil {
		delete(s.seeking, id)
	}
}

func (s *Service) seekAt(ctx context.Context, at netip.AddrPort, every time.Duration) (*punch.Conn, error) {
	socket, _, err := s.open(ctx)
	if err != nil {
		return nil, err
	}
	return socket.Again(ctx, at, func() time.Duration { return every })
}
