package folders

import (
	"context"
	"errors"
	"time"

	"bindnet/backend/internal/pairing"
)

func (s *Service) settle(ctx context.Context) {
	if !s.settling.TryLock() {
		return
	}
	defer s.settling.Unlock()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	forget(ctx, s.db, time.Now())
	folders, err := loadAll(ctx, s.db)
	if err != nil {
		return
	}
	for _, f := range folders {
		if f.Notice {
			s.sendEnd(ctx, f)
		}
	}
}

func (s *Service) sendEnd(ctx context.Context, f Folder) {
	p, err := s.peers.LiveByID(ctx, f.PairingID)
	if err == nil {
		// Uma resposta, seja qual for, ja chegou la: vem por dentro do TLS conferido com
		// a CA do no, nunca de outro servidor. So a falta dela se repete.
		if err := s.send(ctx, p, Message{Action: "end", ShareID: f.ID}); err != nil && pairing.PeerStatus(err) == 0 && !errors.Is(err, errTooOld) {
			return
		}
	}
	_, _ = s.update(ctx, f.ID, func(f *Folder) error {
		f.Notice = false
		return nil
	})
}
