package access

import (
	"net"
	"net/http"
	"strings"

	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/relay"
)

// Gate decide os pedidos que o nginx pergunta (auth_request) e os que este no
// repassa a favor de um par.
type Gate struct {
	*node.Node
	Relay *relay.Relay
	// Relayed conta os acessos aos servicos deste no feitos a favor de outros.
	Relayed  Ledger
	grants   grantCache
	arrivals arrivals
	holders  holders
}

// headerTLSName traz o nome com que a ligacao TLS foi aberta no nginx (SNI).
const headerTLSName = "X-Bindnet-TLS-Name"

// fromThisComputer: o endereco que o nginx viu e deste computador.
func fromThisComputer(r *http.Request) bool {
	ip := net.ParseIP(strings.TrimSpace(r.Header.Get(headerOriginalIP)))
	return ip != nil && netaddr.IsHostOwn(ip)
}

// openedForPairedNodes: a ligacao foi aberta com o nome do canal direto, que
// so os outros nos usam (o agente traz por ele os celulares, e chega ao nginx
// com o endereco deste computador). Seja qual for o site pedido la dentro,
// conta como pedido de fora: precisa do token do emparelhamento.
func openedForPairedNodes(r *http.Request) bool {
	name := strings.TrimSuffix(strings.TrimSpace(r.Header.Get(headerTLSName)), ".")
	return strings.EqualFold(name, netaddr.DirectDomain)
}

// headerOriginalPort traz a porta de onde o nginx viu chegar a ligacao.
const headerOriginalPort = "X-Original-Port"

// tunnelled: o pedido veio por dentro de um fio que o outro no abriu pelo gateway
// (ver ways.Tunnels). Sem isto passava por internet direta quando ela existe.
// from e o endereco de onde o nginx a viu chegar.
func (s *Gate) tunnelled(r *http.Request, from string) bool {
	return s.Tunnels.Has(from, r.Header.Get(headerOriginalPort))
}
