package secondstep

import (
	"context"
	"net/http"
	"time"

	"bindnet/backend/internal/auth/secondstep/passkey"
	"bindnet/backend/internal/auth/secondstep/recovery"
)

// proof volta a provar quem e: a senha e, se houver segundo passo, tambem ele.
// Uma sessao aberta num computador esquecido nao chega para mudar isto.
type proof struct {
	Password string `json:"password"`
	Answer
}

func (s *Service) prove(ctx context.Context, who Who, p proof) error {
	if wait, _ := s.passwords.Reserve(s.now()); wait > 0 {
		return &Refusal{Status: http.StatusTooManyRequests, Message: "Demasiadas senhas erradas. Espere e tente de novo.", Wait: wait}
	}
	if !s.host.Password(p.Password) {
		s.host.Audit.Record(ctx, "second_step_refused", who.User, map[string]any{"method": "password"})
		return &Refusal{Status: http.StatusForbidden, Message: "A senha não está certa."}
	}
	s.passwords.Reset()
	_, err := s.Check(ctx, who, p.Answer)
	return err
}

type keyView struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

type view struct {
	Enabled       bool       `json:"enabled"`
	CodeSince     *time.Time `json:"codeSince"`
	Passkeys      []keyView  `json:"passkeys"`
	RecoveryLeft  int        `json:"recoveryLeft"`
	PasskeyOrigin string     `json:"passkeyOrigin"`
}

func (s *Service) view(ctx context.Context) (view, error) {
	state, err := s.vault.State(ctx)
	shown := view{state.Enabled(), state.CodeSince, []keyView{}, state.Recovery, passkey.Origin}
	for _, key := range state.Passkeys {
		shown.Passkeys = append(shown.Passkeys, keyView{key.ID, key.Name, key.CreatedAt, key.LastUsedAt})
	}
	return shown, err
}

// remove desliga um meio, ou todos. Sem nenhum, a entrada volta a pedir so a senha.
func (s *Service) remove(ctx context.Context, who Who, what, id string) error {
	var err error
	switch what {
	case "code":
		err = s.vault.RemoveSecret(ctx)
	case "passkey":
		err = s.vault.RemovePasskey(ctx, id)
	case "all":
		err = s.vault.Clear(ctx)
	default:
		return &Refusal{Status: http.StatusBadRequest, Message: "Pedido inválido."}
	}
	if err != nil {
		return err
	}
	s.host.Audit.Record(ctx, "second_step_removed", who.User, map[string]any{"method": what})
	s.notify("Segundo passo alterado", "Foi desligado um meio de segundo passo na entrada do painel. Se não foi você, mude a senha.")
	return nil
}

func (s *Service) newRecovery(ctx context.Context, who Who) ([]string, error) {
	state, err := s.vault.State(ctx)
	if err != nil {
		return nil, err
	}
	if !state.Enabled() {
		return nil, &Refusal{Status: http.StatusConflict, Message: "Ligue primeiro o segundo passo."}
	}
	codes, digests, err := recovery.New()
	if err == nil {
		err = s.vault.ReplaceRecovery(ctx, digests)
	}
	if err != nil {
		return nil, err
	}
	s.host.Audit.Record(ctx, "recovery_codes_replaced", who.User, nil)
	s.notify("Códigos de recuperação novos", "Foram criados códigos de recuperação do painel; os anteriores deixaram de servir. Se não foi você, mude a senha.")
	return codes, nil
}
