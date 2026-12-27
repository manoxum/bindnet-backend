package reconcile

import (
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/relay"
)

// Reconciler confirma o estado dos emparelhamentos do outro lado e
// reencontra os que mudaram de endereco.
type Reconciler struct {
	*node.Node
	// Relay ouve o que cada par diz da repartilha.
	Relay   *relay.Relay
	locate  model.Locator
	syncing syncing
}
