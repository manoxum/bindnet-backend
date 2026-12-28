package behind

import (
	"context"
	"io"
	"slices"

	"bindnet/backend/internal/pairing/model"
)

// Carry leva a ligacao ao canal direto deste no. O nginx pede la o token como a qualquer
// outra, e ela conta pelo meio por onde se abriu. Retirado um servico, fecha-se e abre-se outra.
func (s *Behind) Carry(ctx context.Context, p model.Pairing, stream io.ReadWriteCloser, medium string) {
	edge, err := s.Tunnels.JoinBy(ctx, p.ID, medium)
	if err != nil || edge == nil {
		stream.Close()
		return
	}
	granted, _ := s.Gate.Granted(ctx, p, medium)
	s.Tunnels.Carry(edge, stream, func(ctx context.Context) bool {
		now, err := s.LiveByID(ctx, p.ID)
		if err != nil {
			return false
		}
		left, err := s.Gate.Granted(ctx, now, medium)
		return err != nil || !slices.ContainsFunc(granted, func(name string) bool { return !slices.Contains(left, name) })
	})
}
