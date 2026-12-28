package secondstep

import (
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bindnet/backend/internal/auth/secondstep/passkey"
	"bindnet/backend/internal/auth/secondstep/vault"
)

// Header diz a um programa atualizado que falta o segundo passo e que meios ha.
// O corpo e texto simples: um programa antigo mostra-o tal e qual.
const Header = "Bindnet-Second-Step"

// Refusal e uma recusa com texto para a pessoa. Nunca e 401: os programas
// antigos liam-no como senha errada.
type Refusal struct {
	Status  int
	Message string
	Wait    time.Duration
	Methods []string
}

func (r *Refusal) Error() string { return r.Message }

// Refuse responde com a recusa; qualquer outro erro e uma falha nossa, e fecha.
func Refuse(w http.ResponseWriter, err error) {
	refusal, ok := err.(*Refusal)
	if !ok {
		log.Printf("[backend] segundo passo: %v", err)
		refusal = &Refusal{Status: http.StatusServiceUnavailable, Message: "Não foi possível confirmar o segundo passo. Tente de novo daqui a pouco."}
	}
	if len(refusal.Methods) > 0 {
		w.Header().Set(Header, strings.Join(refusal.Methods, ", "))
	}
	if refusal.Wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(refusal.Wait.Seconds())+1))
	}
	http.Error(w, refusal.Message, refusal.Status)
}

// methods sao os meios por que se pode responder.
func methods(state vault.State) []string {
	var found []string
	if state.CodeSince != nil {
		found = append(found, "code")
	}
	if len(state.Passkeys) > 0 {
		found = append(found, "passkey")
	}
	if state.Recovery > 0 {
		found = append(found, "recovery")
	}
	return found
}

func refused(state vault.State, message string) *Refusal {
	return &Refusal{Status: http.StatusForbidden, Message: message, Methods: methods(state)}
}

// missing e a resposta a quem so trouxe a senha.
func missing(state vault.State) *Refusal {
	if state.CodeSince == nil {
		return refused(state, "Falta o segundo passo. Este Bindnet pede uma chave de acesso, que só funciona no navegador, em "+passkey.Origin()+
			". Noutro programa use um código de recuperação, ou ligue também o código temporário nas configurações do painel.")
	}
	return refused(state, "Falta o segundo passo: o código temporário da sua aplicação de códigos. "+
		"Se este programa não o pede, atualize-o ou entre pelo painel no navegador.")
}

func waiting(state vault.State, wait time.Duration) *Refusal {
	minutes := int(wait.Minutes()) + 1
	text := "Demasiados códigos errados. Espere " + strconv.Itoa(minutes) + " min"
	if len(state.Passkeys) > 0 {
		text += ", use uma chave de acesso"
	}
	return &Refusal{Status: http.StatusTooManyRequests, Message: text + " ou use um código de recuperação.", Wait: wait, Methods: methods(state)}
}

// WrongPassword recusa uma prova sem mexer na sessao, que continua a valer.
func WrongPassword() *Refusal {
	return &Refusal{Status: http.StatusForbidden, Message: "A senha não está certa."}
}

func TooManyPasswords(wait time.Duration) *Refusal {
	return &Refusal{Status: http.StatusTooManyRequests, Message: "Demasiadas senhas erradas. Espere e tente de novo.", Wait: wait}
}
