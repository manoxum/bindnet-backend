package access

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"strings"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
)

const (
	// headerTLSVersion e a versao do TLS que o nginx usou com quem pede.
	headerTLSVersion = "X-Bindnet-TLS-Version"
	maxToken         = 256
)

// credential e o que um pedido mostra para dizer de que emparelhamento vem.
type credential struct {
	id, token string
	// bound: o token esta preso ao certificado que se mostrou no TLS.
	bound       bool
	certificate []byte
	// gateway: entrou pelo servidor do gateway, que le tudo o que nao vier por
	// dentro de um TLS dos dois nos.
	gateway bool
}

func shownBy(r *http.Request) (credential, bool) {
	c := credential{token: strings.TrimSpace(r.Header.Get(signing.HeaderBound)), bound: true}
	entrance := r.Header.Get(headerEntrance)
	c.gateway = entrance == "gateway" || entrance == "" && r.Header.Get(headerViaGateway) != ""
	if c.token == "" {
		c.token, c.bound = strings.TrimSpace(r.Header.Get(signing.HeaderToken)), false
	} else {
		c.certificate = signing.ClientCertificate(r.Header.Get(signing.HeaderClientCertificate))
		if len(c.certificate) == 0 || r.Header.Get(headerTLSVersion) != "TLSv1.3" {
			return c, false
		}
	}
	id, _, ok := strings.Cut(c.token, ".")
	c.id = id
	return c, ok && len(c.token) <= maxToken && protocol.UUIDPattern.MatchString(id)
}

// key distingue o que se guarda sobre este pedido: o mesmo token com outro
// certificado, ou por outra entrada, e outro caso.
func (c credential) key() string {
	sum := sha256.Sum256(c.certificate)
	return c.token + "|" + hex.EncodeToString(sum[:8]) + "|" + map[bool]string{true: "g"}[c.gateway]
}

// proves diz se quem pede tem a chave de p. O token fixo ja so vale para quem nunca
// mostrou conhecer o que esta preso a ligacao: um celular ou um no antigo. De um
// computador, nunca pelo gateway, cujo servidor o le.
func (s *Gate) proves(ctx context.Context, p model.Pairing, c credential) bool {
	if c.bound {
		if !signing.HoldsBound(p.ID, p.SharedKey, c.token, c.certificate) {
			return false
		}
		s.Ways.Lines.Proved(p.ID)
		return true
	}
	if p.SharedKey == "" || subtle.ConstantTimeCompare([]byte(signing.Token(p.ID, p.SharedKey)), []byte(c.token)) != 1 {
		return false
	}
	// O app ainda nao tem o tunel cifrado ate ao computador (ver WORKSTATE.md): o
	// token fixo so lhe serve onde o TLS acaba neste no, nunca pelo gateway, e so ate
	// mostrar o outro uma vez.
	if p.Mobile {
		return !s.Ways.Lines.Shown(p.ID) && !(c.gateway && s.Ways.Lines.Known(p))
	}
	if s.Ways.Lines.Known(p) {
		return false
	}
	if c.gateway {
		return false
	}
	// Pergunta-se ao proprio no, pelo TLS dele: sem resposta, nao passa.
	modern, err := s.Ways.Modern(ctx, p)
	return err == nil && !modern
}
