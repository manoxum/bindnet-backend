package node

import (
	"context"
	"net"
	"net/http"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/sealed"
)

// ErrNoDirect: agora nao se abre ligacao a esse no. Nada chegou a sair, por isso
// o mesmo pedido pode seguir por outro caminho.
var ErrNoDirect = sealed.ErrUnopened

// Direct leva bytes a outro no pela internet direta, por intermedio do agente
// (ver meshdirect; ligado no arranque). Por dentro vai o TLS dos dois nos.
type Direct interface {
	// Dial abre um fio de bytes ate ao canal direto (netaddr.DirectDomain) do no.
	Dial(ctx context.Context, p model.Pairing) (net.Conn, error)
	// Arrived diz se o outro no tem agora ligacoes abertas a este por ali.
	Arrived(ctx context.Context, p model.Pairing) bool
	// PhoneMedium e o meio por onde o agente traz agora um celular ("" sem saber).
	PhoneMedium(ctx context.Context, p model.Pairing) string
}

type noDirect struct{}

func (noDirect) Dial(context.Context, model.Pairing) (net.Conn, error) { return nil, ErrNoDirect }
func (noDirect) Arrived(context.Context, model.Pairing) bool           { return false }
func (noDirect) PhoneMedium(context.Context, model.Pairing) string     { return "" }

// SetDirect liga a internet direta.
func (s *Node) SetDirect(direct Direct) { s.direct, s.Ways.Internet = direct, direct.Dial }

// Carry leva um pedido ao servico host de p (ver ways.Carry).
func (s *Node) Carry(p model.Pairing, host string, r *http.Request) (*http.Response, error) {
	return s.Ways.Carry(p, host, r)
}

// CallPeer faz um pedido a API do outro no, cifrado sempre que ja se sabe quem ele
// e (ver ways.Call).
func (s *Node) CallPeer(ctx context.Context, p model.Pairing, method, suffix string, body any, key string, out any) error {
	return s.Ways.Call(ctx, p, s.PanelPort, method, suffix, body, key, out)
}

// Direct devolve a internet direta; por ligar, nunca ha.
func (s *Node) Direct() Direct {
	if s.direct == nil {
		return noDirect{}
	}
	return s.direct
}
