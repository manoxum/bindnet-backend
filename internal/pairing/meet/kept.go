package meet

import (
	"bindnet/backend/internal/pairing/store"
	"context"
	"encoding/json"
	"maps"
	"net/netip"
	"time"
)

// key: em panel_config, os enderecos dos emparelhados e a porta deste (muitos NAT repetem-na).
const key = "pairing_direct_links"

// Depois de cair procura-se depressa; a seguir, o bastante para segurar a porta no NAT.
const (
	quickFor = 2 * time.Minute
	slowly   = 5 * time.Second
)

type kept struct {
	Port   int                       `json:"port"`
	Peers  map[string]netip.AddrPort `json:"peers"`
	Phones map[string]netip.AddrPort `json:"phones,omitempty"`
}

func (s *Service) restore(ctx context.Context) {
	var text string
	var saved kept
	if s.DB.QueryRowContext(ctx, `SELECT value FROM panel_config WHERE key = $1`, key).Scan(&text) != nil || json.Unmarshal([]byte(text), &saved) != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.kept = saved
}

// save grava o que mudou; com change a falso nada se escreve.
func (s *Service) save(change func(*kept) bool) {
	s.mu.Lock()
	next := kept{s.kept.Port, maps.Clone(s.kept.Peers), maps.Clone(s.kept.Phones)}
	if next.Peers == nil {
		next.Peers = map[string]netip.AddrPort{}
	}
	if next.Phones == nil {
		next.Phones = map[string]netip.AddrPort{}
	}
	if s.socket != nil {
		next.Port = s.socket.Port()
	}
	if !change(&next) {
		s.mu.Unlock()
		return
	}
	s.kept = next
	s.mu.Unlock()
	text, _ := json.Marshal(next)
	_, _ = s.DB.Exec(`INSERT INTO panel_config (key, value, updated_at) VALUES ($1, $2, CURRENT_TIMESTAMP)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = CURRENT_TIMESTAMP`, key, string(text))
}

func (s *Service) keep(id string, at netip.AddrPort) {
	s.save(func(k *kept) bool {
		same := k.Peers[id] == at && k.Port == s.kept.Port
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
		wanted := ids[id] && s.allowed(ctx, id) && !s.Up(id) && !s.near(at)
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

func (s *Service) again(ctx context.Context, id string, at netip.AddrPort) {
	if socket, _, err := s.open(ctx); err == nil {
		started := time.Now()
		conn, err := socket.Seek(ctx, at, func() time.Duration {
			if time.Since(started) < quickFor {
				return knockFor
			}
			return slowly
		})
		if err == nil {
			s.introduce(conn, true)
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
