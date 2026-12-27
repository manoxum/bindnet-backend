package access

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
)

// Lado do dono (C): o pedido traz o token de um par (B) e diz ser a favor de
// outro no (A). E o par quem o diz; um par que minta e indistinguivel de um
// pedido dele proprio, tal como sempre foi.

// relayOrigin junta todos os valores do cabecalho: dois cabecalhos separados nao
// podem passar por um so.
func relayOrigin(r *http.Request) string {
	return strings.TrimSpace(strings.Join(r.Header.Values(signing.HeaderRelayFor), ","))
}

// relayable: o dono deixa o par repartilhar host, e a origem e um unico no que
// nao e este (seria uma volta) nem o proprio par. Uma lista de origens quer
// dizer que ja houve outro intermediario, e so se aceita um.
func (s *Gate) relayable(ctx context.Context, p model.Pairing, host, origin string) bool {
	if !protocol.FingerprintPattern.MatchString(origin) || origin == p.PeerFingerprint || p.Mobile || !p.Reshares(host) {
		return false
	}
	me, err := s.Identity(ctx)
	return err == nil && origin != me.Fingerprint
}

// Use e quantas vezes, e ate quando, um no usou um servico deste por um par.
// Fica em memoria: serve para o dono ver o que se passa, nao e um registo.
type Use struct {
	Requests int64
	LastAt   time.Time
}

const maxUses = 1024

// Ledger junta os acessos por par, servico e origem.
type Ledger struct {
	mu   sync.Mutex
	uses map[string]Use
}

func useKey(pairingID, host, origin string) string { return pairingID + "|" + host + "|" + origin }

func (l *Ledger) count(allowed bool, pairingID, host, origin string, now time.Time) {
	if !allowed || origin == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	key := useKey(pairingID, host, origin)
	use, known := l.uses[key]
	if l.uses == nil || !known && len(l.uses) >= maxUses {
		l.uses = map[string]Use{}
	}
	l.uses[key] = Use{Requests: use.Requests + 1, LastAt: now}
}

// Of soma o uso de um servico e de tudo o que esta abaixo dele.
func (l *Ledger) Of(pairingID, service, origin string) Use {
	l.mu.Lock()
	defer l.mu.Unlock()
	var total Use
	for key, use := range l.uses {
		parts := strings.Split(key, "|")
		if parts[0] != pairingID || parts[2] != origin || !model.Covers(service, parts[1]) {
			continue
		}
		total.Requests += use.Requests
		if use.LastAt.After(total.LastAt) {
			total.LastAt = use.LastAt
		}
	}
	return total
}
