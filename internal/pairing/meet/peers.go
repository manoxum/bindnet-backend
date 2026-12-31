package meet

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"slices"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/sealed"
	"bindnet/backend/internal/pairing/store"
)

// ErrNoLink: por esta ligacao nao se pode apresentar essa sessao. Nada saiu.
var ErrNoLink = errors.New("sem ligação direta para esta sessão")

// owes: revogou-se aqui, e o outro lado ainda nao o soube.
func owes(p model.Pairing) bool {
	return !p.Mobile && p.State == model.StateRevokedLocal && strings.HasPrefix(p.LastError, model.NoticePending)
}

// between e o que ha entre este no e o do outro lado de l.
func (s *Service) between(ctx context.Context, l *link) (p model.Pairing, paired, pending bool) {
	all, err := store.List(ctx, s.DB)
	if err != nil {
		return p, false, true
	}
	for _, one := range all {
		switch {
		case one.PeerFingerprint != l.peer.Fingerprint || one.Mobile:
		case owes(one):
			s.Ways.Reverse.Asked(one.ID, l.over) // o aviso, assinado, segue por aqui (ver reconcile)
		case one.Live(time.Now()) && s.allowed(ctx, one.ID):
			return one, true, false
		case !one.ConfirmExpired(time.Now()) && slices.Contains([]string{model.StatePendingIn, model.StatePendingOut, model.StateConfirming}, one.State):
			pending = true
		}
	}
	return p, false, pending
}

// allowed: o dono aceita a internet direta em alguma sessao com este no.
func (s *Service) allowed(ctx context.Context, id string) bool {
	rules, err := media.Get(ctx, s.DB, id)
	return err == nil && slices.Contains(slices.Concat(rules.Services, rules.Control, rules.Display), media.P2P)
}

func (s *Service) paired(ctx context.Context, fingerprint string) bool {
	active, err := s.ActiveWith(ctx, fingerprint)
	return err != nil || active
}

// Up: ha agora uma ligacao direta provada a este no.
func (s *Service) Up(id string) bool { return s.proved(id) != nil }

func (s *Service) proved(id string) *link {
	s.mu.Lock()
	defer s.mu.Unlock()
	for l := range s.links {
		if l.wire != nil && l.id == id {
			return l
		}
	}
	return nil
}

// presents: o dono aceita a internet direta na sessao que por aqui se apresenta. A ligacao
// de apresentacao tambem leva dados quando se aceita o gateway: uma sessao que so aceite
// esse nao pode vir por aqui.
func (s *Service) presents(ctx context.Context, id, suffix string) bool {
	rules, err := media.Get(ctx, s.DB, id)
	if err != nil {
		return false
	}
	if suffix == "/services" {
		return slices.Contains(rules.Services, media.P2P)
	}
	direct := false
	for _, accepted := range [][]string{rules.Control, rules.Display} {
		if slices.Contains(accepted, media.P2P) {
			direct = true
		} else if slices.Contains(accepted, media.Gateway) {
			return false
		}
	}
	return direct
}

// Dial abre, pela ligacao direta, um fio a uma rota assinada do outro no.
func (s *Service) Dial(ctx context.Context, p model.Pairing, suffix, name string) (io.ReadWriteCloser, error) {
	l := s.proved(p.ID)
	if l == nil || !s.presents(ctx, p.ID, suffix) {
		return nil, ErrNoLink
	}
	return l.upgrade(ctx, p, suffix, name)
}

// direct abre um fio ate ao canal direto de p.
func (l *link) direct(ctx context.Context, p model.Pairing) (io.ReadWriteCloser, error) {
	return l.upgrade(ctx, p, sealed.Suffix, sealed.Upgrade)
}

func (l *link) upgrade(ctx context.Context, p model.Pairing, suffix, name string) (io.ReadWriteCloser, error) {
	stream, err := l.conn.Open(ctx)
	if err != nil {
		return nil, err
	}
	// O fio dura mais do que o pedido que o abriu.
	return protocol.UpgradeOver(context.Background(), stream, p, suffix, name, upgradeWait)
}

// near: ha uma ligacao aberta a este endereco, ainda que por provar (a de um aviso).
func (s *Service) near(at netip.AddrPort) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for l := range s.links {
		if l.conn.Remote() == at {
			return true
		}
	}
	return false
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
