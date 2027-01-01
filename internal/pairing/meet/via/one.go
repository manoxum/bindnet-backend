package via

import (
	"context"
	"errors"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
)

// one pergunta a um no, pelo primeiro caminho que abrir.
func (v *Via) one(ctx context.Context, p model.Pairing, question ask, wait time.Duration) (found, error) {
	for way := range v.Ways.Paths(ctx, p, nil) {
		conn, err := way.Dial(ctx)
		if ctx.Err() != nil { // outro respondeu antes: o caminho nao tem culpa
			if err == nil {
				conn.Close()
			}
			break
		}
		if err != nil {
			way.Missed()
			continue
		}
		// O fio dura mais do que a pergunta. Um no antigo nao conhece esta rota e recusa-a.
		stream, err := protocol.UpgradeOver(context.Background(), conn, p, path, upgrade, lineWait)
		if err != nil {
			return found{}, err
		}
		stop := context.AfterFunc(ctx, func() { _ = stream.Close() })
		var said answer
		if err = say(stream, question); err == nil {
			err = hear(stream, wait, &said)
		}
		if !stop() || err != nil || !said.Found {
			stream.Close()
			return found{}, errors.Join(ErrUnknown, err)
		}
		return found{stream, said.At}, nil
	}
	return found{}, ErrUnknown
}
