package entry

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"maps"
	"sync"
	"time"
)

const (
	ticketLifetime = 30 * time.Second
	maxTickets     = 32
)

type ticket struct {
	session string
	pairing string
	until   time.Time
}

// Tickets guarda as provas de identidade acabadas de dar: cada uma abre um so
// terminal, para um so no, na mesma sessao do painel.
type Tickets struct {
	mu   sync.Mutex
	open map[string]ticket
}

// Issue da um bilhete a quem acabou de provar a senha.
func (t *Tickets) Issue(session, pairing string, now time.Time) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	maps.DeleteFunc(t.open, func(_ string, item ticket) bool { return !now.Before(item.until) })
	if len(t.open) >= maxTickets {
		return "", errors.New("demasiados pedidos de terminal; espere um momento")
	}
	if t.open == nil {
		t.open = map[string]ticket{}
	}
	value := hex.EncodeToString(raw)
	t.open[value] = ticket{session: session, pairing: pairing, until: now.Add(ticketLifetime)}
	return value, nil
}

// Redeem gasta o bilhete e diz para que no era. Mesmo recusado fica gasto.
func (t *Tickets) Redeem(value, session string, now time.Time) (pairing string, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	item, found := t.open[value]
	delete(t.open, value)
	if !found || session == "" || item.session != session || !now.Before(item.until) {
		return "", false
	}
	return item.pairing, true
}
