package remotecontrol

// Destrancar uma sessao que voltou a perguntar (pacote resume).

import (
	"context"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol/users"
)

// live e o emparelhamento com uma sessao de pe e a chave do acordo que o agente usa.
func (h restoreHost) live(ctx context.Context, id string) (pairing.Pairing, string, error) {
	for _, kind := range []*Service{h.s, h.s.display} {
		e, err := kind.find(ctx, id)
		if err != nil {
			return pairing.Pairing{}, "", err
		}
		if newNode(e.pairing, e.grant, time.Now()).State == StateActive {
			return e.pairing, e.grant.ID, nil
		}
	}
	return pairing.Pairing{}, "", refusal{http.StatusConflict, "não há uma sessão ativa com este nó"}
}

// Unlock confere o PIN ou a senha de uma sessao trancada: a prova e feita com a chave do
// acordo e a entrada que o agente escolheu, com as mesmas tentativas e o mesmo bloqueio.
func (h restoreHost) Unlock(ctx context.Context, id, entry, proof string, near bool) (int, error) {
	p, grant, err := h.live(ctx, id)
	if err == nil {
		p.SharedKey = controlKey(p.SharedKey, grant)
		var u users.User
		u, _, err = h.s.checkPassword(ctx, p, message{GrantID: entry, Proof: proof, near: near})
		if err == nil {
			err = h.s.covers(ctx, u.Rights, id)
		}
	}
	if err != nil {
		return statusOf(err), err
	}
	return http.StatusOK, nil
}
