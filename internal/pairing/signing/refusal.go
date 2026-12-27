package signing

import (
	"crypto/hmac"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	// HeaderFinal marca uma recusa que o outro no daria por qualquer caminho:
	// v1.<instante>.<prova>. A prova cobre o codigo, o emparelhamento, o instante
	// e o desafio e a assinatura do pedido a que responde.
	HeaderFinal = "X-Bindnet-Final"
	// HeaderChallenge e um numero ao acaso, novo em cada pedido.
	HeaderChallenge = "X-Bindnet-Challenge"
)

// NewChallenge faz o numero de um pedido.
func NewChallenge() string {
	number := make([]byte, 16)
	_, _ = rand.Read(number) // nunca falha (crypto/rand)
	return hex.EncodeToString(number)
}

func refusalMAC(sharedKey, id string, status int, instant string, request http.Header) string {
	return mac(sharedKey, "final-refusal-v1", strconv.Itoa(status), id, instant, request.Get(HeaderChallenge), request.Get(HeaderSignature))
}

// SignRefusal marca a resposta com estado status como recusa final. Quem nao
// mandou desafio e um no antigo: recebe a marca que conhece, so com o identificador.
func SignRefusal(answer, request http.Header, id, sharedKey string, status int, now time.Time) {
	if request.Get(HeaderChallenge) == "" {
		answer.Set(HeaderFinal, id)
		return
	}
	instant := strconv.FormatInt(now.Unix(), 10)
	answer.Set(HeaderFinal, "v1."+instant+"."+refusalMAC(sharedKey, id, status, instant, request))
}

// RefusalProven diz se a recusa e mesmo do outro no e responde a este pedido.
func RefusalProven(answer, request http.Header, id, sharedKey string, status int, now time.Time) bool {
	version, rest, _ := strings.Cut(answer.Get(HeaderFinal), ".")
	instant, proof, _ := strings.Cut(rest, ".")
	at, err := strconv.ParseInt(instant, 10, 64)
	if version != "v1" || err != nil || sharedKey == "" || request.Get(HeaderChallenge) == "" {
		return false
	}
	if age := now.Sub(time.Unix(at, 0)); age > signatureWindow || age < -signatureWindow {
		return false
	}
	return hmac.Equal([]byte(refusalMAC(sharedKey, id, status, instant, request)), []byte(proof))
}

// SettleRefusal deixa em HeaderFinal o identificador do emparelhamento quando a
// recusa traz a prova, e nada quando nao traz: e o que protocol.Final le.
func SettleRefusal(response *http.Response, request http.Header, id, sharedKey string) {
	proven := response.StatusCode >= 300 && RefusalProven(response.Header, request, id, sharedKey, response.StatusCode, time.Now())
	response.Header.Del(HeaderFinal)
	if proven {
		response.Header.Set(HeaderFinal, id)
	}
}
