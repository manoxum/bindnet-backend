package secondstep

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"

	"bindnet/backend/internal/auth/secondstep/passkey"
	"bindnet/backend/internal/auth/secondstep/recovery"
	"bindnet/backend/internal/auth/secondstep/totp"
)

const (
	issuer      = "Bindnet"
	maxPasskeys = 20
	maxName     = 60
)

// expired: o registo comecado ja nao existe (prazo, reinicio ou outra sessao).
var expired = &Refusal{Status: http.StatusConflict, Message: "Este pedido expirou. Comece de novo."}

// setup e o que a pessoa le uma vez para configurar a aplicacao de codigos.
type setup struct {
	ID     string `json:"id"`
	Secret string `json:"secret"`
	URI    string `json:"uri"`
}

// startCode so prepara o segredo: nada muda na entrada ate confirmCode.
func (s *Service) startCode(who Who) (setup, error) {
	secret, err := totp.NewSecret()
	if err != nil {
		return setup{}, err
	}
	id, err := s.secrets.Put(who.Owner, secret, s.now())
	return setup{id, totp.Text(secret), totp.URI(secret, issuer, who.User)}, err
}

// confirmCode liga o codigo temporario depois de um codigo certo. Devolve os
// codigos de recuperacao se este for o primeiro meio ligado.
func (s *Service) confirmCode(ctx context.Context, who Who, id, code string) ([]string, error) {
	secret, ok := s.secrets.Peek(who.Owner, id, s.now())
	if !ok {
		return nil, expired
	}
	step, ok := totp.Match(secret, strings.Join(strings.Fields(code), ""), s.now())
	if !ok {
		return nil, &Refusal{Status: http.StatusUnprocessableEntity, Message: "Código errado. Confirme se a hora do telefone e a do servidor estão certas."}
	}
	if _, ok := s.secrets.Take(who.Owner, id, s.now()); !ok {
		return nil, expired
	}
	codes, digests, err := recovery.New()
	if err != nil {
		return nil, err
	}
	seeded, err := s.vault.SaveSecret(ctx, secret, step, digests)
	return s.enabled(ctx, who, "code", codes, seeded, err)
}

type offer struct {
	ID      string `json:"id"`
	Options any    `json:"options"`
}

func (s *Service) startPasskey(ctx context.Context, who Who, name string) (offer, error) {
	state, err := s.vault.State(ctx)
	if err != nil {
		return offer{}, err
	}
	if len(state.Passkeys) >= maxPasskeys {
		return offer{}, &Refusal{Status: http.StatusConflict, Message: "Já há demasiadas chaves de acesso. Retire uma primeiro."}
	}
	owner, err := holder(who.User, state)
	if err != nil {
		return offer{}, err
	}
	options, challenge, err := passkey.Register(owner)
	if err != nil {
		return offer{}, err
	}
	if name = strings.TrimSpace(name); name == "" {
		name = "Chave de acesso"
	}
	if runes := []rune(name); len(runes) > maxName {
		name = string(runes[:maxName])
	}
	id, err := s.registrations.Put(who.Owner, registration{challenge, name}, s.now())
	return offer{id, options}, err
}

func (s *Service) confirmPasskey(ctx context.Context, who Who, id string, response json.RawMessage) ([]string, error) {
	started, ok := s.registrations.Take(who.Owner, id, s.now())
	if !ok {
		return nil, expired
	}
	credential, err := started.challenge.Registered(response)
	if err != nil {
		log.Printf("[backend] registo de chave de acesso recusado: %q", reason(err))
		return nil, &Refusal{Status: http.StatusUnprocessableEntity, Message: "A chave de acesso não foi aceite. Abra o painel em " + passkey.Origin() + " e tente de novo."}
	}
	codes, digests, err := recovery.New()
	if err != nil {
		return nil, err
	}
	seeded, err := s.vault.AddPasskey(ctx, started.name, started.challenge.Holder.Handle, credential, digests)
	return s.enabled(ctx, who, "passkey", codes, seeded, err)
}

func (s *Service) enabled(ctx context.Context, who Who, method string, codes []string, seeded bool, err error) ([]string, error) {
	if err != nil {
		return nil, err
	}
	s.host.Audit.Record(ctx, "second_step_added", who.User, map[string]any{"method": method})
	s.notify("Segundo passo alterado", "Foi ligado um meio de segundo passo na entrada do painel. Se não foi você, mude a senha.")
	if !seeded {
		return []string{}, nil
	}
	if first, ok := ctx.Value(turnedOn{}).(*bool); ok {
		*first = true
	}
	return codes, nil
}

// Ask pede a prova de posse de uma passkey a quem ja provou a senha ou ja tem
// sessao. O desafio serve uma vez e so a quem o pediu.
func (s *Service) Ask(ctx context.Context, who Who) (any, error) {
	state, err := s.vault.State(ctx)
	if err != nil {
		return nil, err
	}
	if len(state.Passkeys) == 0 {
		return nil, refused(state, "Não há nenhuma chave de acesso registada.")
	}
	owner, err := holder(who.User, state)
	if err != nil {
		return nil, err
	}
	options, challenge, err := passkey.Ask(owner)
	if err != nil {
		return nil, err
	}
	id, err := s.challenges.Put(who.Owner, challenge, s.now())
	return offer{id, options}, err
}
