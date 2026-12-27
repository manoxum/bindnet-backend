package signing

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"strings"
)

// Compromisso e revelacao, como na comparacao numerica do Bluetooth: quem pede
// manda o resumo do seu numero, quem aceita manda o seu, e so entao o primeiro o
// mostra. Quem se meta pelo caminho tem de escolher as suas chaves antes de
// saber que codigo vai sair, e fica com uma hipotese num milhao.

// NonceSize e o tamanho, em bytes, do numero de cada lado.
const NonceSize = 32

// Party e o que um lado poe no codigo: a chave, quem diz ser e a sua CA.
type Party struct {
	PublicKey, Fingerprint, CA, Nonce string
}

func hashParts(parts ...string) []byte {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\n")))
	return sum[:]
}

// Commitment prende quem pede as suas escolhas, sem mostrar o numero.
func Commitment(id string, issuer Party) string {
	return hex.EncodeToString(hashParts("bindnet-pair-commit-v2", id, issuer.PublicKey, issuer.Fingerprint, digest([]byte(issuer.CA)), issuer.Nonce))
}

// Opens diz se o numero mostrado e o do compromisso.
func Opens(commitment, id string, issuer Party) bool {
	return len(issuer.Nonce) == 2*NonceSize && hmac.Equal([]byte(Commitment(id, issuer)), []byte(commitment))
}

// Code e o codigo de 6 digitos que as duas pessoas comparam.
func Code(id string, issuer, receiver Party) string {
	parts := []string{"bindnet-pair-code-v2", id}
	for _, one := range []Party{issuer, receiver} {
		parts = append(parts, one.PublicKey, one.Fingerprint, digest([]byte(one.CA)), one.Nonce)
	}
	value := binary.BigEndian.Uint64(hashParts(parts...)) % 1_000_000
	return fmt.Sprintf("%03d %03d", value/1000, value%1000)
}

// O segredo do convite (128 bits, no QR) dispensa o codigo: so quem o leu no
// ecra faz estas provas, e cada uma cobre as chaves e a CA de quem a faz.

// PhoneProof e a prova do celular, no pedido.
func PhoneProof(secretHex, id string, phone Party) string {
	return mac(secretHex, "bindnet-invite-v2", "phone", id, phone.PublicKey, phone.Fingerprint, digest([]byte(phone.CA)))
}

// ComputerProof e a do computador, na aceitacao; cobre tambem a chave do celular.
func ComputerProof(secretHex, id, phoneKey string, computer Party) string {
	return mac(secretHex, "bindnet-invite-v2", "computer", id, phoneKey, computer.PublicKey, computer.Fingerprint, digest([]byte(computer.CA)))
}

// Same compara duas provas sem dizer onde diferem.
func Same(a, b string) bool { return a != "" && hmac.Equal([]byte(a), []byte(b)) }

// Mark resume valores numa marca curta, so para ver se mudaram.
func Mark(parts ...string) string { return hex.EncodeToString(hashParts(parts...))[:16] }
