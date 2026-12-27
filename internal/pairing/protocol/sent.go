package protocol

import (
	"context"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
)

// HeaderFinal vem numa recusa que o outro no daria por qualquer caminho: traz o
// identificador do emparelhamento, que so poe quem conferiu a assinatura. Sem
// ele, a resposta pode ser de um servidor que ficou com o endereco do no.
const HeaderFinal = "X-Bindnet-Final"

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
