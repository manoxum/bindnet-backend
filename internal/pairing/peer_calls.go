package pairing

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/protocol"
)

// ErrMaybeDone: o pedido saiu e a resposta nao chegou. O outro no pode te-lo
// feito, por isso nao se repete por outro caminho.
var ErrMaybeDone = errors.New("a ligação caiu depois de o pedido sair e o outro Bindnet pode já o ter feito; confirme antes de repetir")

// DialAny abre uma ligacao de bytes ao outro no, a /{id}{suffix} da API entre
// nos, pelo primeiro caminho que servir. Ha um so pedido de cada vez: o outro no
// nunca fica com uma ligacao a mais.
func (s *Service) DialAny(ctx context.Context, p Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	var failures []error
	for path := range s.PeerPaths(ctx, p) {
		stream, err := s.upgrade(ctx, p, path, suffix, name, patience)
		if err == nil {
			return stream, nil
		}
		var refused *protocol.PeerError
		if errors.As(err, &refused) && refused.Final {
			return nil, err
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if refused == nil {
			path.Missed()
		}
		failures = append(failures, err)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(failures) == 0 {
		return nil, ErrNotLive
	}
	return nil, errors.Join(failures...)
}

func (s *Service) upgrade(ctx context.Context, p Pairing, path Path, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	if path.Over == nil {
		return protocol.UpgradeAt(ctx, path.Base, p, suffix, name, patience)
	}
	conn, err := s.Direct().Dial(ctx, p)
	if err != nil {
		return nil, err
	}
	return protocol.UpgradeOver(ctx, conn, p, suffix, name, patience)
}

// CallPeer faz um pedido JSON assinado ao outro no. suffix comeca por
// "/<id do emparelhamento>/". Uma recusa (4xx) sem a marca do outro no so vale se
// nenhum outro caminho chegar a ele: um IP guardado pode ja ser de outro servidor.
func (s *Service) CallPeer(ctx context.Context, p Pairing, method, suffix string, body, out any) error {
	var failures []string
	var refusal error
	for path := range s.PeerPaths(ctx, p) {
		var sent Sent
		err := protocol.CallBase(sent.Watch(ctx), path.Over, path.Base, method, suffix, body, p.ID, p.SharedKey, out)
		if err == nil {
			return nil
		}
		var refused *protocol.PeerError
		switch {
		case errors.As(err, &refused) && refused.Final:
			return err
		case refused != nil && refused.Status < 500:
			if refusal == nil {
				refusal = err
			}
			continue
		case method != http.MethodGet && sent.Maybe():
			return fmt.Errorf("%w (%v)", ErrMaybeDone, err)
		}
		if refused == nil && ctx.Err() == nil {
			path.Missed()
		}
		failures = append(failures, err.Error())
	}
	switch {
	case refusal != nil:
		return refusal
	case len(failures) == 0:
		return errors.New("nenhum canal do outro Bindnet responde")
	}
	return fmt.Errorf("o outro Bindnet não respondeu (%s)", strings.Join(failures, "; "))
}
