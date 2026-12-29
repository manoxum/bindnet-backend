// Package phones guarda o que a internet direta precisa de saber dos telefones: se o QR
// esta a mostra, com que chave cada telefone emparelhado assina as batidas e de que
// endereco veio a ultima que se aceitou.
package phones

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"net/netip"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/punch"
)

const (
	// Shown: sem a janela do QR dar sinal este tempo, deixa de se atender.
	Shown = 90 * time.Second
	// skew: quanto o relogio do telefone pode diferir do deste computador.
	skew = 2 * time.Minute
	// valid: quanto vale, para o endereco dela, uma batida aceite.
	valid = time.Minute
)

type entry struct {
	id string
	at time.Time
}

// Book e seguro entre fios; o valor vazio serve.
type Book struct {
	mu    sync.Mutex
	open  bool
	until time.Time
	keys  map[string][]byte // por emparelhamento
	seen  map[[16]byte]time.Time
	from  map[netip.AddrPort]entry
}

func (b *Book) Open() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open, b.until = true, time.Now().Add(Shown)
}

// Keep segura a janela aberta. Depois de fechada nao a volta a abrir.
func (b *Book) Keep() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.open {
		b.until = time.Now().Add(Shown)
	}
}

// Close: a janela fechou-se ou o pedido chegou.
func (b *Book) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.open = false
}

// Showing: o QR esta a mostra.
func (b *Book) Showing() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.open && time.Now().Before(b.until)
}

// Key e a chave das batidas de um emparelhamento, a partir do segredo que os dois tem.
func Key(shared string) ([]byte, bool) {
	secret, err := hex.DecodeString(shared)
	if err != nil || len(secret) == 0 {
		return nil, false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte("bindnet-phone-knock-v1"))
	return mac.Sum(nil), true
}

// Load passa a aceitar as batidas destes emparelhamentos (segredo de cada um) e so destes.
func (b *Book) Load(shared map[string]string) {
	keys := map[string][]byte{}
	for id, secret := range shared {
		if key, ok := Key(secret); ok {
			keys[id] = key
		}
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.keys = keys
	for from, one := range b.from {
		if keys[one.id] == nil {
			delete(b.from, from)
		}
	}
}

// Any: ha telefones que podem bater.
func (b *Book) Any() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.keys) > 0
}

// Knock diz se a batida e de um telefone emparelhado, recente e nunca vista.
func (b *Book) Knock(from netip.AddrPort, mine, tag [16]byte) bool {
	now := time.Now()
	sent := time.Unix(int64(binary.BigEndian.Uint64(mine[:8])), 0)
	if age := now.Sub(sent); age > skew || age < -skew {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	for id, key := range b.keys {
		want := punch.PhoneTag(key, mine)
		if !hmac.Equal(want[:], tag[:]) {
			continue
		}
		for old, at := range b.seen {
			if now.Sub(at) > 2*skew {
				delete(b.seen, old)
			}
		}
		if _, repeated := b.seen[mine]; repeated {
			return false
		}
		if b.seen == nil {
			b.seen, b.from = map[[16]byte]time.Time{}, map[netip.AddrPort]entry{}
		}
		if b.from == nil {
			b.from = map[netip.AddrPort]entry{}
		}
		b.seen[mine], b.from[from] = now, entry{id, now}
		return true
	}
	return false
}

// At e o emparelhamento cuja batida veio ha pouco deste endereco; "" se nenhum.
func (b *Book) At(from netip.AddrPort) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	one, ok := b.from[from]
	if !ok || time.Since(one.at) > valid {
		return ""
	}
	return one.id
}
