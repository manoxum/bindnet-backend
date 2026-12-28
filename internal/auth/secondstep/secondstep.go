// Package secondstep e o segundo passo da entrada no painel: codigo temporario,
// passkey ou codigo de recuperacao, depois da senha. Desligado ate a pessoa o
// ligar nas definicoes. Quem o usa e o pacote auth, que so abre a sessao depois
// de Check; aqui nunca se abrem sessoes.
package secondstep

import (
	"bindnet/backend/internal/platform/config"
	"context"
	"database/sql"
	"net/http"
	"time"

	"bindnet/backend/internal/auth/limits"
	"bindnet/backend/internal/auth/secondstep/passkey"
	"bindnet/backend/internal/auth/secondstep/pending"
	"bindnet/backend/internal/auth/secondstep/vault"
)

// DefaultKeyPath fica no volume do backend, ao lado de admin.json.
var DefaultKeyPath = config.DataDir() + "/second-step.key"

type auditRecorder interface {
	Record(ctx context.Context, event, username string, details map[string]any)
}

// Host e o que o pacote auth empresta.
type Host struct {
	// Session diz de quem e o pedido; id distingue as sessoes entre si.
	Session  func(*http.Request) (Who, bool)
	Password func(string) bool
	Audit    auditRecorder
	// Notify avisa a pessoa (sino do painel e canais ligados); pode ser nil.
	Notify func(title, message string)
	// TurnedOn corre quando o primeiro meio fica ligado, antes da resposta: as
	// sessoes abertas so com a senha acabam ai, menos a do pedido. Pode ser nil.
	TurnedOn func(http.ResponseWriter, *http.Request) error
}

// turnedOn marca, no pedido, que o segundo passo passou a contar.
type turnedOn struct{}

// Who e quem responde: Owner liga os desafios a uma sessao ou ao ecra de entrada.
type Who struct{ Owner, User string }

// Entering e quem ainda esta a entrar, sem sessao.
func Entering(user string) Who { return Who{"login", user} }

type Service struct {
	vault vault.Vault
	host  Host
	now   func() time.Time

	// guesses trava os codigos errados, na entrada e nas definicoes; passwords
	// trava a senha errada nas definicoes (na entrada ha o limite do login).
	guesses, passwords limits.Backoff

	challenges    pending.Box[passkey.Challenge]
	registrations pending.Box[registration]
	secrets       pending.Box[[]byte]
}

type registration struct {
	challenge passkey.Challenge
	name      string
}

func New(db *sql.DB, keyPath string) *Service {
	return &Service{vault: vault.Vault{DB: db, Key: vault.Keyfile(keyPath)}, now: time.Now}
}

// Reset desliga o segundo passo: e a saida de emergencia, so para quem tem o
// servidor na mao. As sessoes e a senha ficam como estao.
func (s *Service) Reset(ctx context.Context) error { return s.vault.Clear(ctx) }

// State serve o comando de emergencia e as definicoes.
func (s *Service) State(ctx context.Context) (vault.State, error) { return s.vault.State(ctx) }

func (s *Service) notify(title, message string) {
	if s.host.Notify != nil {
		s.host.Notify(title, message)
	}
}

// holder junta as chaves registadas; todas partilham o mesmo identificador.
func holder(user string, state vault.State) (passkey.Holder, error) {
	found := passkey.Holder{Name: user}
	for _, key := range state.Passkeys {
		found.Handle = key.UserHandle
		found.Keys = append(found.Keys, key.Credential)
	}
	if found.Handle != nil {
		return found, nil
	}
	var err error
	found.Handle, err = passkey.NewHandle()
	return found, err
}
