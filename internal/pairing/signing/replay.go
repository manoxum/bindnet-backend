package signing

import (
	"strconv"
	"sync"
	"time"
)

const (
	// repeatGrace: quem envia assina de novo em cada tentativa, ao segundo; a
	// mesma assinatura so chega duas vezes quando repete logo a seguir (outro
	// canal, toque repetido) e uma rede fraca pode atrasar a segunda copia.
	repeatGrace = 10 * time.Second
	// maxPerPairing: cada emparelhamento tem a sua conta, para um no nao
	// gastar a dos outros. Folga larga: mais de dez pedidos por segundo
	// durante a janela inteira.
	maxPerPairing = 1 << 12
)

type seenSignature struct {
	first time.Time
	until time.Time
}

// Replays lembra as assinaturas aceites enquanto a janela de tempo ainda as
// deixaria passar: copiar um pedido da rede e voltar a envia-lo deixa de servir.
type Replays struct {
	mu   sync.Mutex
	seen map[string]map[string]seenSignature
}

// Seen guarda os pedidos aceites por este no.
var Seen = &Replays{}

// Fresh diz se um pedido ja conferido, do emparelhamento pairing, e novo. A
// repeticao imediata do mesmo pedido ainda passa.
func (r *Replays) Fresh(pairing, signature, timestampRaw string, now time.Time) bool {
	return r.fresh(pairing, signature, timestampRaw, now, repeatGrace)
}

// Once e o mesmo para uma prova com numero proprio: nunca serve duas vezes.
func (r *Replays) Once(pairing, proof, timestampRaw string, now time.Time) bool {
	return r.fresh(pairing, proof, timestampRaw, now, -1)
}

func (r *Replays) fresh(pairing, signature, timestampRaw string, now time.Time, grace time.Duration) bool {
	timestamp, err := strconv.ParseInt(timestampRaw, 10, 64)
	if err != nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	seen := r.seen[pairing]
	if known, found := seen[signature]; found && now.Before(known.until) {
		return now.Sub(known.first) <= grace
	}
	if len(seen) >= maxPerPairing {
		for key, known := range seen {
			if !now.Before(known.until) {
				delete(seen, key)
			}
		}
		if len(seen) >= maxPerPairing {
			return false
		}
	}
	if seen == nil {
		seen = map[string]seenSignature{}
		if r.seen == nil {
			r.seen = map[string]map[string]seenSignature{}
		}
		r.seen[pairing] = seen
	}
	// Um pouco alem da janela: Verify compara com o relogio de quando chegou.
	seen[signature] = seenSignature{first: now, until: time.Unix(timestamp, 0).Add(signatureWindow + time.Minute)}
	return true
}
