package terminal

import (
	"errors"
	"strings"

	"golang.org/x/crypto/ssh"

	"bindnet/backend/internal/pairing/meshssh/hostkeys"
	"bindnet/backend/internal/pairing/meshssh/supervise"
	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
)

const maxReason = 300

// ending e o motivo por que um terminal fechou.
type ending struct {
	reason, message string
	known, seen     string
}

func (e *ending) Error() string { return e.reason }

func (e *ending) notice() flow.Notice {
	return flow.Notice{Type: flow.TypeClosed, Reason: e.reason, Message: e.message, Known: e.known, Seen: e.seen}
}

var endings = map[string]string{
	"ended":               "A sessão terminou.",
	"browser":             "O browser fechou a ligação.",
	"identity":            "A confirmação de identidade expirou ou já foi usada. Tente de novo.",
	"limit":               "Já há demasiados terminais abertos. Feche um e tente de novo.",
	"idle":                "Fechado por inatividade.",
	"session":             "A sessão do painel terminou.",
	"pairing":             "O emparelhamento com este nó terminou.",
	"mode":                "O modo da malha deste Bindnet deixou de receber serviços.",
	"lost":                "O outro Bindnet fechou a ligação: retirou o SSH, terminou o emparelhamento ou ficou sem rede.",
	"credentials":         "Utilizador ou senha do SSH recusados.",
	"protocol":            "O browser enviou dados inesperados e a ligação foi fechada.",
	supervise.Unconfirmed: "Não foi possível confirmar que o acesso continua permitido.",
}

func because(reason string) *ending { return &ending{reason: reason, message: endings[reason]} }

// failure explica porque a sessao nao abriu.
func (s *Service) failure(err error) *ending {
	var changed *hostkeys.Changed
	var unknown *hostkeys.Unknown
	var refused *ssh.OpenChannelError
	switch {
	case errors.As(err, &changed):
		return &ending{reason: "hostkey_changed", known: changed.Known, seen: changed.Seen,
			message: "A chave do outro Bindnet não é a que estava guardada. A senha não foi enviada. Pode ser uma reinstalação dele, ou alguém no meio da ligação: confirme com o dono antes de aceitar."}
	case errors.As(err, &unknown):
		return &ending{reason: "hostkey_unknown", seen: unknown.Seen,
			message: "Este nó tem uma versão antiga, que não assina a chave. A senha não foi enviada. Confirme a impressão digital com o dono."}
	case errors.As(err, &refused):
		return &ending{reason: "refused", message: shorten(refused.Message)}
	case strings.Contains(err.Error(), "unable to authenticate"):
		return because("credentials")
	}
	return &ending{reason: "refused", message: shorten(s.Reason(err))}
}

// shorten limita o texto que vem do outro no; uma pagina de erro de um proxy no
// caminho nao e uma explicacao.
func shorten(text string) string {
	text = strings.TrimSpace(text)
	if text == "" || strings.HasPrefix(text, "<") {
		return "O outro Bindnet não respondeu ao pedido de SSH."
	}
	if runes := []rune(text); len(runes) > maxReason {
		return string(runes[:maxReason]) + "…"
	}
	return text
}
