package routerconn

import (
	"context"
	"errors"
	"time"
)

// ErrBusy: já há uma sessão Telnet com o router aberta agora.
var ErrBusy = errors.New("o router está ocupado com outra operação; tente de novo")

// sessionSlot garante uma só sessão Telnet de cada vez com o router (visto
// várias vezes na sessão partilhada por `screen`: o firmware só aceita uma).
// Canal de tamanho 1 em vez de sync.Mutex: permite devolver ErrBusy depressa
// em vez de bloquear o pedido à espera de uma sessão anterior terminar.
var sessionSlot = make(chan struct{}, 1)

// sessionWait: tempo máximo a esperar antes de devolver ErrBusy. Curto de
// propósito - o painel deve poder tentar de novo, nunca ficar pendurado.
const sessionWait = 3 * time.Second

// WithSession corre fn com a sessão reservada; devolve ErrBusy se outra
// operação já a tiver, e o contexto também cancela a espera.
func WithSession(ctx context.Context, fn func(context.Context) error) error {
	wait, cancel := context.WithTimeout(ctx, sessionWait)
	defer cancel()
	select {
	case sessionSlot <- struct{}{}:
	case <-wait.Done():
		return ErrBusy
	}
	defer func() { <-sessionSlot }()
	return fn(ctx)
}
