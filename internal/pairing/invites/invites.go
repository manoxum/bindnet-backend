// Package invites guarda os convites do QR: um segredo de 128 bits que so quem o
// leu no ecra conhece, com que o celular e o computador se conferem um ao outro
// sem comparar codigos. Vivem so em memoria, valem pouco tempo e servem uma vez.
package invites

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/signing"
)

const (
	// Life e quanto tempo um QR serve.
	Life        = 10 * time.Minute
	secretBytes = 16
	// maxLive: o painel pede um novo cada vez que mostra o QR; os mais antigos saem.
	maxLive = 8
)

type invite struct {
	secret string
	until  time.Time
}

// Invites sao os convites por usar.
type Invites struct {
	mu   sync.Mutex
	live []invite
}

// New faz um convite e devolve o segredo tal como vai no QR.
func (i *Invites) New(now time.Time) (secret string, until time.Time) {
	one := invite{signing.NewNonce(secretBytes), now.Add(Life)}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.clean(now)
	if len(i.live) >= maxLive {
		i.live = i.live[1:]
	}
	i.live = append(i.live, one)
	raw, _ := hex.DecodeString(one.secret)
	return base64.RawURLEncoding.EncodeToString(raw), one.until
}

// Take gasta o convite que fez a prova do celular e devolve o segredo dele, com
// que o computador faz a sua. Uma prova errada nao gasta nenhum.
func (i *Invites) Take(id string, phone signing.Party, proof string, now time.Time) (secret string, ok bool) {
	i.mu.Lock()
	defer i.mu.Unlock()
	i.clean(now)
	for at, one := range i.live {
		if signing.Same(signing.PhoneProof(one.secret, id, phone), proof) {
			i.live = append(i.live[:at:at], i.live[at+1:]...)
			return one.secret, true
		}
	}
	return "", false
}

func (i *Invites) clean(now time.Time) {
	kept := i.live[:0]
	for _, one := range i.live {
		if now.Before(one.until) {
			kept = append(kept, one)
		}
	}
	i.live = kept
}

// CAKey e o resumo da chave publica da CA, como vai no QR.
func CAKey(caPEM string) (string, error) {
	block, _ := pem.Decode([]byte(caPEM))
	if block == nil {
		return "", errors.New("a CA deste Bindnet não está pronta")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(certificate.RawSubjectPublicKeyInfo)
	return base64.RawURLEncoding.EncodeToString(sum[:]), nil
}
