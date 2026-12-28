// Package passkey regista e confere chaves de acesso (WebAuthn) com a biblioteca
// go-webauthn. As chaves so valem em https://admin.bindnet.<dominio base>.
package passkey

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"sync"

	"bindnet/backend/internal/platform/domain"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
)

// RPID e o nome exato do painel, e nao o do portal: assim nem o portal nem
// outro site da rede (todos debaixo do mesmo dominio) podem pedir a chave.
func RPID() string { return domain.Admin() }

// Origin e a unica aceite. O nginx, o IP, o HTTP e os dominios publicos dos
// tuneis mostram o mesmo painel, mas ficam com o codigo temporario.
func Origin() string { return domain.AdminURL() }

// party constroi-se quando e preciso: o dominio so se sabe no arranque.
var party = sync.OnceValue(func() *webauthn.WebAuthn {
	return must(webauthn.New(&webauthn.Config{
		RPID: RPID(), RPDisplayName: "Bindnet", RPOrigins: []string{Origin()},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey: protocol.ResidentKeyRequirementPreferred,
			// A senha ja foi confirmada: a chave e o segundo passo, e exigir PIN ou
			// biometria deixava de fora chaves de seguranca simples.
			UserVerification: protocol.VerificationPreferred,
		},
	}))
})

func must(party *webauthn.WebAuthn, err error) *webauthn.WebAuthn {
	if err != nil {
		panic(err) // o dominio ja foi validado: so falha se este ficheiro estiver errado
	}
	return party
}

// ErrCloned: o contador andou para tras, sinal de que a chave foi copiada.
var ErrCloned = errors.New("o contador da chave de acesso recuou")

// Holder e o administrador visto pela WebAuthn.
type Holder struct {
	Name   string
	Handle []byte
	Keys   []webauthn.Credential
}

func (h Holder) WebAuthnID() []byte                         { return h.Handle }
func (h Holder) WebAuthnName() string                       { return h.Name }
func (h Holder) WebAuthnDisplayName() string                { return h.Name }
func (h Holder) WebAuthnCredentials() []webauthn.Credential { return h.Keys }

// NewHandle identifica o administrador perante os aparelhos, sem dizer quem e.
func NewHandle() ([]byte, error) {
	handle := make([]byte, 32)
	_, err := rand.Read(handle)
	return handle, err
}

// Challenge e um desafio a espera de resposta.
type Challenge struct {
	Holder Holder
	data   webauthn.SessionData
}

// Register prepara o registo; options vai tal e qual para o navegador.
func Register(holder Holder) (options any, challenge Challenge, err error) {
	creation, data, err := party().BeginRegistration(holder, webauthn.WithExclusions(webauthn.Credentials(holder.Keys).CredentialDescriptors()))
	if err != nil {
		return nil, Challenge{}, err
	}
	return creation.Response, Challenge{holder, *data}, nil
}

func (c Challenge) Registered(response json.RawMessage) (*webauthn.Credential, error) {
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return nil, err
	}
	return party().CreateCredential(c.Holder, c.data, parsed)
}

// Ask prepara a prova de posse de uma das chaves ja registadas.
func Ask(holder Holder) (options any, challenge Challenge, err error) {
	assertion, data, err := party().BeginLogin(holder)
	if err != nil {
		return nil, Challenge{}, err
	}
	return assertion.Response, Challenge{holder, *data}, nil
}

// Proved confere a resposta. keys sao as chaves tal como estao agora na base:
// uma retirada depois do desafio ja nao serve, e o contador e o mais recente.
func (c Challenge) Proved(response json.RawMessage, keys []webauthn.Credential) (*webauthn.Credential, error) {
	c.Holder.Keys = keys
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return nil, err
	}
	credential, err := party().ValidateLogin(c.Holder, c.data, parsed)
	if err == nil && credential.Authenticator.CloneWarning {
		err = ErrCloned
	}
	return credential, err
}
