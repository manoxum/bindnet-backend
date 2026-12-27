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

// cutWhenUnusable fecha a ligacao aberta daqui ao outro no (porta local) assim que
// o emparelhamento acabe ou este no deixe de receber. O terminal do painel tem a
// sua propria vigia, com o motivo a mostrar (terminal/upkeep.go).
func (s *SSH) cutWhenUnusable(ctx context.Context, stream io.Closer, id string) {
	reason := supervise.Until(ctx, func(ctx context.Context) (string, error) {
		reason, err := s.ended(ctx, id)
		if reason == "" && err == nil && !s.MeshMode(ctx).CanReceive() {
			return "mode", nil
		}
		return reason, err
	})
	if reason != "" {
		_ = stream.Close()
	}
}

// ended diz se o emparelhamento deixou de valer.
func (s *SSH) ended(ctx context.Context, id string) (string, error) {
	p, err := store.Get(ctx, s.DB, id)
	if errors.Is(err, model.ErrNotFound) || err == nil && !p.Live(time.Now()) {
		return "pairing", nil
	}
	return "", err
}

func (s *SSH) withdrawn(ctx context.Context, granted records.SSHPeer) (string, error) {
	if reason, err := s.ended(ctx, granted.PairingID); reason != "" || err != nil {
		return reason, err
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
