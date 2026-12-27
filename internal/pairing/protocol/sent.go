package protocol

import (
	"context"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/signing"
)

// HeaderFinal vem numa recusa que o outro no daria por qualquer caminho. O que
// passa na rede e a prova de signing.SignRefusal; quem leva o pedido confere-a
// (signing.SettleRefusal) e deixa aqui o identificador do emparelhamento,
// ou nada. Um valor que nao passou por essa conferencia nunca chega a Final.
const HeaderFinal = signing.HeaderFinal

// Refusing marca como final qualquer recusa que se escreva em w. So para quem ja
// conferiu a assinatura do pedido e da a mesma resposta por qualquer caminho.
func Refusing(w http.ResponseWriter, r *http.Request, p model.Pairing) http.ResponseWriter {
	return &refusing{w, r, p}
}

type refusing struct {
	http.ResponseWriter
	request *http.Request
	p       model.Pairing
}

func (w *refusing) WriteHeader(status int) {
	if status >= http.StatusMultipleChoices {
		Refuse(w.ResponseWriter, w.request, w.p, status)
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *refusing) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// Refuse marca como final a recusa que se vai dar ao pedido r, ja conferido, de p.
func Refuse(w http.ResponseWriter, r *http.Request, p model.Pairing, status int) {
	signing.SignRefusal(w.Header(), r.Header, p.ID, p.SharedKey, status, time.Now())
}

// Final diz se o outro no recusou de vez: tentar outro caminho nao muda nada.
func Final(response *http.Response, pairingID string) bool {
	return pairingID != "" && response.Header.Get(HeaderFinal) == pairingID
}

// Sent acompanha um pedido para se saber se chegou a ter ligacao. Sem ela nada
// saiu, e o mesmo pedido pode ir por outro caminho.
type Sent struct{ connected atomic.Bool }

// Watch devolve o contexto com que se faz o pedido.
func (s *Sent) Watch(ctx context.Context) context.Context {
	return httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { s.connected.Store(true) }})
}

// Maybe diz se o outro no pode ter recebido alguma coisa.
func (s *Sent) Maybe() bool { return s.connected.Load() }
