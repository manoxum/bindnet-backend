package secondstep

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"bindnet/backend/internal/auth/secondstep/passkey"
	"bindnet/backend/internal/auth/secondstep/recovery"
	"bindnet/backend/internal/auth/secondstep/totp"
	"bindnet/backend/internal/auth/secondstep/vault"
)

// Answer e a resposta ao segundo passo. Code leva o codigo temporario ou um de
// recuperacao: quem escreve nao tem de dizer qual e.
type Answer struct {
	Code    string         `json:"code"`
	Passkey *PasskeyAnswer `json:"passkey"`
}

type PasskeyAnswer struct {
	ID       string          `json:"id"`
	Response json.RawMessage `json:"response"`
}

// Check confere o segundo passo de quem ja provou a senha. Devolve o meio usado,
// ou vazio se o segundo passo estiver desligado.
func (s *Service) Check(ctx context.Context, who Who, answer Answer) (method string, err error) {
	state, err := s.vault.State(ctx)
	if err != nil {
		return "", err
	}
	if !state.Enabled() {
		return "", nil
	}
	code := strings.Join(strings.Fields(answer.Code), "")
	switch {
	case answer.Passkey != nil:
		method, err = "passkey", s.checkPasskey(ctx, who, state, *answer.Passkey)
	case code == "":
		return "", missing(state)
	case len(code) == totp.Digits:
		method, err = "code", s.checkCode(ctx, who, state, code)
	default:
		method, err = "recovery", s.checkRecovery(ctx, who, state, code)
	}
	var refusal *Refusal
	if errors.As(err, &refusal) {
		s.host.Audit.Record(ctx, "second_step_refused", who.User, map[string]any{"method": method, "reason": refusal.Message})
	}
	if err != nil {
		return "", err
	}
	return method, nil
}

func (s *Service) checkCode(ctx context.Context, who Who, state vault.State, code string) error {
	if state.CodeSince == nil {
		return refused(state, "O código temporário não está ligado. Use uma chave de acesso ou um código de recuperação.")
	}
	secret, err := s.vault.Secret(ctx)
	if errors.Is(err, vault.ErrSealed) {
		log.Printf("[backend] segundo passo: %v", err)
		return refused(state, "Os códigos temporários deixaram de poder ser confirmados neste servidor. Use um código de recuperação.")
	}
	if err != nil {
		return err
	}
	wait, closed := s.guesses.Reserve(s.now())
	if wait > 0 {
		return waiting(state, wait)
	}
	step, ok := totp.Match(secret, code, s.now())
	if !ok {
		if closed {
			s.notify("Códigos errados na entrada do painel", "Alguém escreveu a senha certa e errou o código temporário várias vezes. Se não foi você, mude a senha.")
		}
		return refused(state, "Código errado. Confirme também se a hora do telefone está certa.")
	}
	fresh, err := s.vault.SpendStep(ctx, step)
	if err != nil {
		return err
	}
	if !fresh {
		return refused(state, "Esse código já foi usado. Espere pelo próximo.")
	}
	s.guesses.Reset()
	return nil
}

// checkRecovery nao entra no limite dos codigos: tem 80 bits, nao se adivinha, e
// e a saida de quem ficou travado por os errar.
func (s *Service) checkRecovery(ctx context.Context, who Who, state vault.State, code string) error {
	digest, ok := recovery.Digest(code)
	if ok {
		var err error
		if ok, err = s.vault.SpendRecovery(ctx, digest); err != nil {
			return err
		}
	}
	if !ok {
		return refused(state, "Código errado ou já usado.")
	}
	left := state.Recovery - 1
	s.host.Audit.Record(ctx, "recovery_code_used", who.User, map[string]any{"left": left})
	s.notify("Código de recuperação usado", fmt.Sprintf("Foi usado um código de recuperação do painel. Restam %d.", left))
	return nil
}

func (s *Service) checkPasskey(ctx context.Context, who Who, state vault.State, answer PasskeyAnswer) error {
	challenge, ok := s.challenges.Take(who.Owner, answer.ID, s.now())
	if !ok {
		return refused(state, "O pedido da chave de acesso expirou ou já foi usado. Tente de novo.")
	}
	var keys []webauthn.Credential
	for _, key := range state.Passkeys {
		keys = append(keys, key.Credential)
	}
	credential, err := challenge.Proved(answer.Response, keys)
	if errors.Is(err, passkey.ErrCloned) {
		s.notify("Chave de acesso suspeita", "Uma chave de acesso do painel parece ter sido copiada e foi recusada. Retire-a nas configurações.")
	}
	if err != nil {
		log.Printf("[backend] chave de acesso recusada: %q", reason(err))
		return refused(state, "A chave de acesso não foi aceite. Tente de novo ou use um código.")
	}
	held, err := s.vault.UsedPasskey(ctx, credential)
	if err == nil && !held {
		return refused(state, "Essa chave de acesso já foi retirada.")
	}
	return err
}

// reason junta o pormenor que a biblioteca guarda a parte.
func reason(err error) string {
	var detail *protocol.Error
	if errors.As(err, &detail) {
		return fmt.Sprintf("%s (%s)", detail.Details, detail.DevInfo)
	}
	return err.Error()
}
