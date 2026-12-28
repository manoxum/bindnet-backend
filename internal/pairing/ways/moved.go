package ways

import (
	"context"
	"slices"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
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

const (
	// probeEvery: de quanto em quanto tempo se ve se ja se chega sozinho a quem abriu
	// ligacoes ate aqui.
	probeEvery = 10 * time.Second
	probeWait  = 5 * time.Second
)

// direct diz se a rede local ate p respondeu ha pouco. Enquanto ele abre as ligacoes,
// pergunta-se a parte, para nenhum pedido esperar por um endereco que nao responde.
func (w *Ways) direct(p model.Pairing, lan []string) bool {
	if len(lan) == 0 || !w.Reverse.Has(p.ID, media.Network) {
		return true // sem ligacoes dele vale a ordem de sempre
	}
	w.mu.Lock()
	due := time.Since(w.probed[p.ID]) > probeEvery
	if due {
		if w.probed == nil {
			w.probed = map[string]time.Time{}
		}
		w.probed[p.ID] = time.Now()
	}
	w.mu.Unlock()
	if due {
		go w.probe(p, lan)
	}
	return w.LAN.Warm(lan)
}

// probe liga e confere o certificado: outro aparelho pode ter agora o mesmo endereco.
func (w *Ways) probe(p model.Pairing, lan []string) {
	ctx, cancel := context.WithTimeout(context.Background(), probeWait)
	defer cancel()
	for _, channel := range lan {
		line, err := w.lan(p, channel)
		if err != nil {
			continue
		}
		if conn, err := line.Dial(ctx); err == nil {
			conn.Close()
			w.LAN.Worked(channel)
			return
		}
	}
}
