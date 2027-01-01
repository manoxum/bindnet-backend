package meet

import (
	"context"
	"errors"
	"io"
	"net/netip"
	"slices"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/meet/rules"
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
		case one.Live(time.Now()) && s.accepts(ctx, one.ID, l):
			return one, true, false
		case !one.ConfirmExpired(time.Now()) && slices.Contains([]string{model.StatePendingIn, model.StatePendingOut, model.StateConfirming}, one.State):
			pending = true
		}
	}
	return p, false, pending
}

// accepts: o dono aceita, em alguma sessao com este no, o meio por que l conta.
func (s *Service) accepts(ctx context.Context, id string, l *link) bool {
	return rules.Accepts(ctx, s.DB, id, l.medium())
}

// medium: uma ligacao que passa por outros nos conta como gateway.
func (l *link) medium() string { return rules.Medium(l.conn.Relayed()) }

func (s *Service) paired(ctx context.Context, fingerprint string) bool {
	active, err := s.ActiveWith(ctx, fingerprint)
	return err != nil || active
}

// Up: ha agora uma ligacao direta provada a este no.
func (s *Service) Up(id string) bool { return s.proved(id) != nil }

// Direct diz o mesmo de uma ligacao sem outros nos pelo meio.
func (s *Service) Direct(id string) bool {
	l := s.proved(id)
	return l != nil && !l.conn.Relayed()
}

func (s *Service) proved(id string) *link {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.best(id)
}

// best prefere a ligacao sem ninguem pelo meio; com s.mu.
func (s *Service) best(id string) (found *link) {
	for l := range s.links {
		if l.wire != nil && l.id == id && (found == nil || found.conn.Relayed()) {
			found = l
		}
	}
	return found
}

// Dial abre, pela ligacao direta, um fio a uma rota assinada do outro no.
func (s *Service) Dial(ctx context.Context, p model.Pairing, suffix, name string) (io.ReadWriteCloser, error) {
	l := s.proved(p.ID)
	if l == nil || !rules.Presents(ctx, s.DB, p.ID, suffix, l.medium()) {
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
	if !at.IsValid() { // so se conhece pela malha
		return false
	}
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
	if !from.IsValid() { // pela malha nao ha endereco: a procura pelo ID apresenta-se sozinha
		return nil
	}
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
