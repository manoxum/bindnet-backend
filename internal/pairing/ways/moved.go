package ways

import (
	"context"
	"slices"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/netaddr"
)

// inUse: sem pedidos ha este tempo ja nao ha ligacoes paradas que valha a pena
// vigiar (ver sealed: fecham-se sozinhas antes).
const inUse = time.Minute

func (w *Ways) used(now time.Time) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.usedAt = now
}

// Watch pergunta de vez em quando pelos enderecos deste computador, so enquanto se
// usam servicos de outros nos. O backend corre noutra rede e ninguem o avisa.
func (w *Ways) Watch(ctx context.Context, every time.Duration) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
		w.mu.Lock()
		idle := time.Since(w.usedAt) > inUse
		w.mu.Unlock()
		if idle {
			continue
		}
		if info, ok := netaddr.LookupHost(ctx, ""); ok {
			w.saw(info.Addresses)
		}
	}
}

// saw compara com o que se viu antes. Mudou: as ligacoes paradas podem ser de uma
// rede que ja nao existe, e o proximo pedido nao deve descobri-lo a sua custa. As que
// estao a ser usadas ficam: das que morreram trata a propria ligacao (reach.Watched).
func (w *Ways) saw(addresses []string) {
	sorted := slices.Sorted(slices.Values(addresses))
	now := strings.Join(sorted, ",")
	w.mu.Lock()
	before := w.network
	w.network = now
	w.mu.Unlock()
	if before != "" && before != now {
		w.LAN.Forget()
		w.Lines.Rest()
	}
}
