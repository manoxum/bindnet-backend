package restore

// No computador visitado: e ele que decide se quem quer repor esta perto e se sabe o PIN ou
// a senha. Sem eles definidos aqui, nada se repoe.

import (
	"context"
	"net/http"
	"regexp"

	"bindnet/backend/internal/pairing"
)

// subjectPrefix separa estas provas das de um pedido de sessao: uma nao serve pela outra.
const subjectPrefix = "restore:"

// Respostas a quem pergunta.
const (
	stateReady    = "ready"
	stateFar      = "far"
	stateNoSecret = "nosecret"
	stateLocked   = "locked"
	stateApproved = "approved"
)

var subjectPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// request vai assinado pelo emparelhamento. Sem Proof so se pergunta se vale a pena pedir o
// PIN. PublicAddress e o IP publico de quem pergunta, para quando a ligacao nao o mostra.
type request struct {
	Subject       string `json:"subject,omitempty"`
	Proof         string `json:"passwordProof,omitempty"`
	PublicAddress string `json:"publicAddress,omitempty"`
	// Restored: quem pede vai repor sem PIN, por estar perto; aqui avisa-se quem lá está.
	Restored bool `json:"restored,omitempty"`
}

type reply struct {
	State string `json:"state"`
}

// Host e o que o computador visitado sabe de quem lhe pergunta.
type Host interface {
	// Reopened avisa que o no repos sozinho o que tinha aberto.
	Reopened(ctx context.Context, p pairing.Pairing)
	// Signed confere a assinatura de um no vivo.
	Signed(r *http.Request, id string, body []byte) (pairing.Pairing, error)
	// Near: chegou pela rede local, por USB ou por Bluetooth. Tunnelled: veio por um fio, e o
	// endereco que se ve nao e o dele.
	Near(r *http.Request, p pairing.Pairing) bool
	Tunnelled(r *http.Request) bool
	// Secret diz se este no tem PIN ou senha definidos e se esta bloqueado.
	Secret(ctx context.Context, id string) (has, locked bool, err error)
	// Check confere a prova como a de um pedido de sessao, contando as erradas.
	Check(ctx context.Context, p pairing.Pairing, subject, proof string, pin bool) error
	// Active: ha alguma sessao valida com este no.
	Active(ctx context.Context, id string) (bool, error)
	// Restored avisa quem esta aqui de que o no repos a sessao.
	Restored(ctx context.Context, p pairing.Pairing)
}

// refused e uma recusa com o estado HTTP.
type refused struct {
	status int
	reason string
}

func (r refused) Error() string   { return r.reason }
func (r refused) HTTPStatus() int { return r.status }

// answer decide. De longe o segredo nem se experimenta: dizer que estava certo ajudava a
// adivinha-lo.
func answer(ctx context.Context, host Host, p pairing.Pairing, near, pin bool, ask request) (reply, error) {
	if p.Mobile {
		return reply{}, refused{http.StatusForbidden, "só se repõe a sessão entre computadores"}
	}
	if ask.Proof == "" {
		if !near {
			return reply{stateFar}, nil
		}
		has, locked, err := host.Secret(ctx, p.ID)
		switch {
		case err != nil:
			return reply{}, err
		case !has:
			return reply{stateNoSecret}, nil
		case locked:
			return reply{stateLocked}, nil
		}
		return reply{stateReady}, nil
	}
	if !near {
		return reply{}, refused{http.StatusForbidden, "só se repõe a sessão com os dois na mesma rede, por cabo ou Bluetooth"}
	}
	if !subjectPattern.MatchString(ask.Subject) {
		return reply{}, refused{http.StatusBadRequest, "pedido inválido"}
	}
	active, err := host.Active(ctx, p.ID)
	if err != nil {
		return reply{}, err
	}
	if !active {
		return reply{}, refused{http.StatusConflict, "já não há uma sessão ativa com este computador"}
	}
	if err := host.Check(ctx, p, subjectPrefix+ask.Subject, ask.Proof, pin); err != nil {
		return reply{}, err
	}
	return reply{stateApproved}, nil
}
