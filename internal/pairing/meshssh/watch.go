package meshssh

import (
	"context"
	"errors"
	"io"
	"time"

	"bindnet/backend/internal/pairing/meshssh/records"
	"bindnet/backend/internal/pairing/model"
)

// recheck: uma sessao aberta confere-se a este ritmo, para cair em menos de 2 s
// depois de o acesso acabar (revogado, fora de prazo, oferta retirada, malha
// desligada). E uma leitura a base por segundo, e so com sessoes abertas.
var recheck = time.Second

// cutWhenRefused fecha conn assim que allowed disser que nao. Devolve como parar.
func cutWhenRefused(conn io.Closer, allowed func(context.Context) bool) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		tick := time.NewTicker(recheck)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
			}
			if !allowed(ctx) && ctx.Err() == nil {
				_ = conn.Close()
				return
			}
		}
	}()
	return cancel
}

// live diz se o emparelhamento continua a valer. Uma falha da base nao corta a
// sessao: volta-se a ver no segundo seguinte.
func (s *SSH) live(ctx context.Context, id string) bool {
	_, err := s.LiveByID(ctx, id)
	return err == nil || !errors.Is(err, model.ErrNotLive) || !s.answers(ctx)
}

func (s *SSH) answers(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, recheck)
	defer cancel()
	return s.DB.PingContext(ctx) == nil
}

// servesTo: o outro no ainda pode ter uma sessao SSH neste computador.
func (s *SSH) servesTo(ctx context.Context, id string) bool {
	if !s.live(ctx, id) || !s.MeshMode(ctx).CanSend() {
		return false
	}
	cfg, err := records.GetPeer(ctx, s.DB, id)
	return err != nil || cfg.Offer
}

// usesFrom: este computador ainda pode ter uma sessao no outro no.
func (s *SSH) usesFrom(ctx context.Context, id string) bool {
	return s.live(ctx, id) && s.MeshMode(ctx).CanReceive()
}
