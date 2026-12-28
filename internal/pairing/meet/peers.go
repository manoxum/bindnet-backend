package meet

import (
	"context"
	"io"
	"slices"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/sealed"
	"bindnet/backend/internal/pairing/store"
)

// between e o que ha entre este no e o do outro lado de l.
func (s *Service) between(ctx context.Context, l *link) (p model.Pairing, paired, pending bool) {
	all, err := store.List(ctx, s.DB)
	if err != nil {
		return p, false, true
	}
	for _, one := range all {
		switch {
		case one.PeerFingerprint != l.peer.Fingerprint || one.Mobile:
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

// Dial abre, pela ligacao direta, um fio a uma rota assinada do outro no.
func (s *Service) Dial(ctx context.Context, p model.Pairing, suffix, name string) (io.ReadWriteCloser, error) {
	l := s.proved(p.ID)
	if l == nil {
		return nil, ErrOff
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
