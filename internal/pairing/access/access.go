package access

import (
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
