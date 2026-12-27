// Package totp gera e confere codigos temporarios (RFC 6238 sobre RFC 4226):
// 6 digitos, 30 segundos e HMAC-SHA1, o que as aplicacoes de codigos leem.
// O calculo e so o HMAC da biblioteca padrao.
package totp

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"time"
)

const (
	Digits = 6
	Period = 30
	// drift: passos aceites para tras e para a frente (relogio do telefone).
	drift      = 1
	secretSize = 20
)

var encoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// NewSecret cria um segredo de 160 bits, o tamanho que o RFC 4226 recomenda.
func NewSecret() ([]byte, error) {
	secret := make([]byte, secretSize)
	_, err := rand.Read(secret)
	return secret, err
}

// Text e o segredo como se escreve a mao na aplicacao de codigos.
func Text(secret []byte) string { return encoding.EncodeToString(secret) }

// URI e o conteudo do QR que as aplicacoes de codigos leem.
func URI(secret []byte, issuer, account string) string {
	query := url.Values{"secret": {Text(secret)}, "issuer": {issuer}, "algorithm": {"SHA1"},
		"digits": {fmt.Sprint(Digits)}, "period": {fmt.Sprint(Period)}}
	return (&url.URL{Scheme: "otpauth", Host: "totp", Path: "/" + issuer + ":" + account, RawQuery: query.Encode()}).String()
}

// Match devolve o passo de tempo a que o codigo pertence. Quem chama tem de
// recusar um passo ja usado: o codigo certo continua certo durante a janela.
func Match(secret []byte, code string, now time.Time) (step int64, ok bool) {
	current := now.Unix() / Period
	for candidate := current - drift; candidate <= current+drift; candidate++ {
		if subtle.ConstantTimeCompare([]byte(Code(secret, candidate)), []byte(code)) == 1 {
			step, ok = candidate, true
		}
	}
	return step, ok
}

// Code e o codigo de um passo de tempo.
func Code(secret []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:]) & 0x7fffffff
	return fmt.Sprintf("%0*d", Digits, value%1_000_000)
}
