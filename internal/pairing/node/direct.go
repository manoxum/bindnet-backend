package node

import (
	"context"
	"errors"
	"net"
	"net/http"

	"bindnet/backend/internal/pairing/model"
)

// ErrNoDirect: agora nao ha internet direta com esse no. Nada chegou a sair,
// por isso o mesmo pedido pode seguir por outro caminho.
var ErrNoDirect = errors.New("sem internet direta com o outro Bindnet agora")

// Direct leva pedidos aos servicos de outro no pela internet direta, por
// intermedio do agente (ver meshdirect; ligado no arranque).
type Direct interface {
	// RoundTrip envia um pedido ao canal direto (netaddr.DirectDomain) do no.
	RoundTrip(p model.Pairing, r *http.Request) (*http.Response, error)
	// Dial abre TLS com o canal direto do no.
	Dial(ctx context.Context, p model.Pairing) (net.Conn, error)
	// Arrived diz se o outro no tem agora ligacoes abertas a este por ali.
	Arrived(ctx context.Context, p model.Pairing) bool
	// PhoneMedium e o meio por onde o agente traz agora um celular ("" sem saber).
	PhoneMedium(ctx context.Context, p model.Pairing) string
}

type noDirect struct{}

func (noDirect) RoundTrip(model.Pairing, *http.Request) (*http.Response, error) {
	return nil, ErrNoDirect
}
func (noDirect) Dial(context.Context, model.Pairing) (net.Conn, error) { return nil, ErrNoDirect }
func (noDirect) Arrived(context.Context, model.Pairing) bool           { return false }
func (noDirect) PhoneMedium(context.Context, model.Pairing) string     { return "" }

// SetDirect liga a internet direta.
func (s *Node) SetDirect(direct Direct) { s.direct = direct }

// Direct devolve a internet direta; por ligar, nunca ha.
func (s *Node) Direct() Direct {
	if s.direct == nil {
		return noDirect{}
	}
	return s.direct
}
