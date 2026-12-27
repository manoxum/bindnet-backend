package meshssh

import (
	"context"
	"errors"
	"io"
	"time"

	"bindnet/backend/internal/pairing/meshssh/records"
	"bindnet/backend/internal/pairing/meshssh/supervise"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/store"
)

// cutWhenWithdrawn fecha a sessao servida ao outro no assim que o dono retire o
// SSH, troque a conta ou a senha, termine o emparelhamento ou pare de enviar.
func (s *SSH) cutWhenWithdrawn(ctx context.Context, session io.Closer, granted records.SSHPeer) {
	reason := supervise.Until(ctx, func(ctx context.Context) (string, error) {
		return s.withdrawn(ctx, granted)
	})
	if reason != "" {
		_ = session.Close()
	}
}

func (s *SSH) withdrawn(ctx context.Context, granted records.SSHPeer) (string, error) {
	p, err := store.Get(ctx, s.DB, granted.PairingID)
	if errors.Is(err, model.ErrNotFound) {
		return "pairing", nil
	}
	if err != nil {
		return "", err
	}
	if !p.Live(time.Now()) {
		return "pairing", nil
	}
	if !s.MeshMode(ctx).CanSend() {
		return "mode", nil
	}
	now, err := records.GetPeer(ctx, s.DB, granted.PairingID)
	if err != nil {
		return "", err
	}
	if !now.Offer || now.PasswordHash != granted.PasswordHash || now.Username != granted.Username ||
		now.HostUser != granted.HostUser || now.StartDir != granted.StartDir || now.Target != granted.Target {
		return "ssh", nil
	}
	return "", nil
}
