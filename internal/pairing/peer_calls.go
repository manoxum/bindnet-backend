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
	"bindnet/backend/internal/pairing/ways"
)

// ErrMaybeDone: o pedido saiu e a resposta nao chegou (ver ways.ErrMaybeDone).
var ErrMaybeDone = ways.ErrMaybeDone

type repeatableKey struct{}

// Repeatable marca os pedidos que o outro no aceita duas vezes sem mudar nada
// (oferta, aceitacao, fim): sem resposta por um caminho, seguem pelo seguinte.
func Repeatable(ctx context.Context) context.Context {
	return context.WithValue(ctx, repeatableKey{}, true)
}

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
		if refused == nil || refused.Status >= 500 {
			path.Missed()
		}
		failures = append(failures, err)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(failures) == 0 {
		if p.PeerCA == "" {
			return nil, NoPath(p)
		}
		return nil, ErrNotLive
	}
	return nil, errors.Join(failures...)
}

func (s *Service) upgrade(ctx context.Context, p Pairing, path Path, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	conn, err := path.Dial(ctx)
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
	again, _ := ctx.Value(repeatableKey{}).(bool)
	again = again || method == http.MethodGet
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
		}
		// Sem resposta, ou um erro do servidor: este caminho fica para o fim, mesmo que
		// nao se possa repetir agora. Um endereco que mudou de dono nao bloqueia tudo.
		if ctx.Err() == nil {
			path.Missed()
		}
		if !again && sent.Maybe() {
			return fmt.Errorf("%w (%v)", ErrMaybeDone, err)
		}
		failures = append(failures, err.Error())
	}
	switch {
	case refusal != nil:
		return refusal
	case len(failures) == 0:
		return NoPath(p)
	}
	return fmt.Errorf("o outro Bindnet não respondeu (%s)", strings.Join(failures, "; "))
}
