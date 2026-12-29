package inbound

import (
	"io"
	"net/http"

	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/reconcile"
	"bindnet/backend/internal/pairing/relay"
)

// Endpoints publicos chamados pelo outro Bindnet (sem sessao do painel):
// o pedido so cria um registo pendente; o resto exige o id do pedido (que
// so os dois nos conhecem) e, depois de ativo, a assinatura HMAC.

const maxPendingIn = 20

// Inbound recebe o que o outro Bindnet envia.
type Inbound struct {
	*node.Node
	Sync  *reconcile.Reconciler
	Relay *relay.Relay
	// PhoneAsked avisa de um pedido de telefone (fecha a janela do QR na internet direta).
	PhoneAsked func(id string)
	// requests: o pedido de emparelhamento e a unica escrita aberta a quem nao esta emparelhado.
	requests requestPace
}

func readBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	return io.ReadAll(http.MaxBytesReader(w, r.Body, 64<<10))
}
