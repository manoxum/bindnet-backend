package folders

import (
	"context"
	"errors"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/permissions"
)

// PermissionsChanged faz valer ja o que o dono mudou: avisa o programa e acaba o que deixou de poder.
func (s *Service) PermissionsChanged() {
	s.wake()
	go s.settle(context.Background())
}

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
	// Com a base a falhar nao se acaba nada: so a resposta dela o decide.
	chosen, unknown := permissions.All(ctx, s.db)
	for _, f := range folders {
		// O dono deixou de querer as unidades deste no: as que ca estao saem ja.
		if unknown == nil && f.Direction == In && f.Removable && f.open() && permissions.Level(false, chosen[f.PairingID], permissions.DrivesMount) == permissions.Off {
			_, _ = s.End(ctx, f.ID)
			continue
		}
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

// DriveTerms: Share, o que se partilha daqui ao ligar (off | read | write); Mount, montar aqui os dele.
type DriveTerms struct {
	Share string `json:"share"`
	Mount bool   `json:"mount"`
}

func (s *Service) driveTerms(ctx context.Context, pairings map[string]pairing.Pairing) (map[string]DriveTerms, error) {
	chosen, err := permissions.All(ctx, s.db)
	if err != nil {
		return nil, err
	}
	terms := map[string]DriveTerms{}
	for id, p := range pairings {
		level := func(key string) string { return permissions.Level(p.Mobile, chosen[id], key) }
		terms[id] = DriveTerms{level(permissions.DrivesShare), level(permissions.DrivesMount) == permissions.On}
	}
	return terms, nil
}
