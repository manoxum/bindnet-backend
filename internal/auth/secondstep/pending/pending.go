// Package pending guarda por pouco tempo, so em memoria, o que ficou a meio: o
// desafio de uma passkey ou um segredo por confirmar.
package pending

import (
	"crypto/rand"
	"encoding/hex"
	"sync"
	"time"
)

const (
	lifetime = 5 * time.Minute
	// limit: quem saiba a senha nao enche a memoria a pedir desafios.
	limit = 64
)

type item[T any] struct {
	owner   string
	value   T
	expires time.Time
}

// Box liga cada valor a quem o pediu (uma sessao, ou o ecra de entrada).
type Box[T any] struct {
	mu    sync.Mutex
	items map[string]item[T]
}

// Put guarda o valor e devolve o identificador aleatorio que o abre.
func (b *Box[T]) Put(owner string, value T, now time.Time) (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.items == nil {
		b.items = map[string]item[T]{}
	}
	oldest := ""
	for key, held := range b.items {
		if !now.Before(held.expires) {
			delete(b.items, key)
		} else if oldest == "" || held.expires.Before(b.items[oldest].expires) {
			oldest = key
		}
	}
	if len(b.items) >= limit {
		delete(b.items, oldest)
	}
	b.items[id] = item[T]{owner, value, now.Add(lifetime)}
	return id, nil
}

// Take tira o valor: serve uma so vez, mesmo que a resposta esteja errada.
func (b *Box[T]) Take(owner, id string, now time.Time) (T, bool) {
	value, ok := b.Peek(owner, id, now)
	b.mu.Lock()
	defer b.mu.Unlock()
	// Entre Peek e aqui outro pedido pode te-lo tirado: so um fica com ele.
	_, held := b.items[id]
	delete(b.items, id)
	return value, ok && held
}

// Peek le sem tirar, para quem pode errar e voltar a tentar.
func (b *Box[T]) Peek(owner, id string, now time.Time) (T, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	held, found := b.items[id]
	if !found || held.owner != owner || !now.Before(held.expires) {
		var none T
		return none, false
	}
	return held.value, true
}
