package auth

import (
	"net/http"
	"time"

	"bindnet/backend/internal/auth/secondstep"
)

// owner liga a sessao do pedido aos desafios do segundo passo. Os tokens antigos
// sao iguais em todas as sessoes: nao distinguem quem comecou o que. Cada visita
// ao painel troca-os.
func owner(r *http.Request, admin *Administrator) (secondstep.Who, bool) {
	s, ok := current(r, admin)
	return secondstep.Who{Owner: "session:" + s.ID, User: s.Username}, ok && s.ID != ""
}

// Confirm volta a provar quem e, antes de um acesso mais sensivel do que o painel:
// a senha e, se estiver ligado, o segundo passo, com o travao das configuracoes.
// Responde-se ao erro com secondstep.Refuse.
func (a *Administrator) Confirm(r *http.Request, proof secondstep.Proof) error {
	who, ok := owner(r, a)
	if !ok {
		return &secondstep.Refusal{Status: http.StatusConflict, Message: "Sessão antiga: recarregue o painel e tente de novo."}
	}
	if a.step != nil {
		return a.step.Prove(r.Context(), who, proof)
	}
	if wait, ok := a.confirms.Reserve(time.Now()); !ok {
		return secondstep.TooManyPasswords(wait)
	}
	if !a.validPassword(proof.Password) {
		return secondstep.WrongPassword()
	}
	a.confirms.Reset()
	return nil
}
