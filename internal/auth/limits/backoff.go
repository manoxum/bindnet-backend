package limits

import (
	"sync"
	"time"
)

const (
	// free: erros seguidos sem espera.
	free     = 5
	firstLag = time.Minute
	maxLag   = time.Hour
)

// Backoff: depois de alguns erros seguidos, cada novo erro espera o dobro do
// anterior. E global, como Window: ha um so administrador e a origem do pedido
// pode ser forjada.
type Backoff struct {
	mu       sync.Mutex
	failures int
	until    time.Time
}

// Reserve conta a tentativa como errada antes de a conferir, para pedidos
// simultaneos nao passarem do limite; Reset apaga-a se estiver certa. Devolve
// quanto falta esperar, e se foi esta a tentativa que fechou a porta.
func (l *Backoff) Reserve(now time.Time) (wait time.Duration, closed bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Before(l.until) {
		return l.until.Sub(now), false
	}
	l.failures++
	if l.failures < free {
		return 0, false
	}
	lag := maxLag
	if doublings := l.failures - free; doublings < 6 {
		lag = min(firstLag<<doublings, maxLag)
	}
	l.until = now.Add(lag)
	return 0, l.failures == free
}

// Reset limpa a contagem depois de uma tentativa certa.
func (l *Backoff) Reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.failures, l.until = 0, time.Time{}
}
