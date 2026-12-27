package access

import (
	"context"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/store"
)

// mediumOf diz por que meio chegou o pedido, segundo o nginx; "" quando veio
// do proprio computador: foi o agente que o trouxe (ver Medium).
func mediumOf(r *http.Request) string {
	entrance := r.Header.Get(headerEntrance)
	if entrance == media.Gateway || entrance == "" && r.Header.Get(headerViaGateway) != "" {
		return media.Gateway
	}
	if fromThisComputer(r) {
		return ""
	}
	return media.Of(strings.TrimSpace(r.Header.Get(headerOriginalIP)))
}

// Medium e o meio por onde o par p fez o pedido. O agente entrega as ligacoes
// com o endereco deste computador: de um celular ja so traz os canais aceites
// (""); de um computador so traz a internet direta, e e a ele que se pergunta
// se o esta a fazer. Nenhum cabecalho do pedido o pode dizer.
func (s *Gate) Medium(ctx context.Context, r *http.Request, p model.Pairing) string {
	return s.arrivedBy(ctx, p, mediumOf(r))
}

func (s *Gate) arrivedBy(ctx context.Context, p model.Pairing, seen string) string {
	switch {
	case seen != "" || p.Mobile:
		return seen
	case s.arrivals.recent(p.ID, time.Now()):
		return media.P2P
	case s.Direct().Arrived(ctx, p):
		s.arrivals.saw(p.ID, time.Now())
		return media.P2P
	}
	// Por exemplo por IPv6, que a ponte do Docker mostra com este endereco.
	return media.Network
}

// mediumFor e Medium para quem ainda so tem o identificador do token.
func (s *Gate) mediumFor(ctx context.Context, r *http.Request, id string) string {
	medium := mediumOf(r)
	if medium != "" || s.arrivals.recent(id, time.Now()) {
		return s.arrivedBy(ctx, model.Pairing{ID: id}, medium)
	}
	p, err := store.Get(ctx, s.DB, id)
	if err != nil {
		return media.Network // o token tambem nao vai ser reconhecido
	}
	return s.arrivedBy(ctx, p, medium)
}

// accepts: o dono deixa usar os servicos por este meio.
func (s *Gate) accepts(ctx context.Context, id, medium string) bool {
	rules, err := media.Get(ctx, s.DB, id)
	return err == nil && allows(rules.Services, medium)
}

func allows(services []string, medium string) bool {
	return medium == "" || slices.Contains(services, medium)
}

// arrivalTTL poupa uma pergunta ao agente por pedido. So se guarda o sim: uma
// ligacao acabada de abrir nao pode ser recusada pelo nao de ha pouco.
const arrivalTTL = time.Second

type arrivals struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

func (a *arrivals) recent(id string, now time.Time) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	at, ok := a.seen[id]
	return ok && now.Sub(at) < arrivalTTL
}

func (a *arrivals) saw(id string, now time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.seen == nil || len(a.seen) > 1024 {
		a.seen = map[string]time.Time{}
	}
	a.seen[id] = now
}

// PeerMedium e Medium para a API entre nos, onde o nginx diz a entrada em
// X-Bindnet-Channel e o endereco em X-Forwarded-For.
func (s *Gate) PeerMedium(ctx context.Context, r *http.Request, p model.Pairing) string {
	ip := net.ParseIP(protocol.RequestSource(r))
	switch {
	case ip == nil:
		return media.Gateway
	case netaddr.IsHostOwn(ip):
		return s.arrivedBy(ctx, p, "")
	}
	return media.Of(ip.String())
}
