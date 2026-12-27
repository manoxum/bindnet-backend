// Package limits trava a adivinhacao da senha (Window) e dos codigos do segundo
// passo (Backoff).
package limits

import (
	"sync"
	"time"
)

const (
	WindowAttempts = 10
	windowLength   = time.Minute
)

// Window trava a adivinhacao da senha do painel. O limite e global, e
// nao por IP: o painel tem um unico administrador e o X-Forwarded-For pode ser
// forjado por quem faz o pedido. As sessoes ja abertas nao sao afetadas.
type Window struct {
	mu       sync.Mutex
	started  time.Time
	attempts int
}

// Reserve conta a tentativa antes de conferir a senha, para pedidos
// simultaneos nao passarem do limite. Devolve quanto falta esperar se recusar.
func (l *Window) Reserve(now time.Time) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.started) >= windowLength {
		l.started, l.attempts = now, 0
	}
	if l.attempts >= WindowAttempts {
		return windowLength - now.Sub(l.started), false
	}
	l.attempts++
	return 0, true
}

// Reset limpa a contagem depois de um login correto.
func (l *Window) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.attempts = 0
}
