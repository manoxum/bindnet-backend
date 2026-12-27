package access

import (
	"cmp"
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
)

// bridged: o nginx viu uma ponte dos contentores deste computador. Pode ter sido
// o agente a trazer o pedido, ou outra ligacao que a ponte esconde.
const bridged = "bridge"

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
	address := strings.TrimSpace(r.Header.Get(headerOriginalIP))
	if media.Bridge(address) {
		return bridged
	}
	return mediumFrom(address)
}

// mediumFrom: sem um endereco que se perceba nao se sabe por onde veio, e conta
// como o meio mais aberto.
func mediumFrom(address string) string {
	if net.ParseIP(address) == nil {
		return media.Gateway
	}
	return media.Of(address)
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
	case seen == "" && p.Mobile, seen != "" && seen != bridged:
		return seen
	case s.arrivals.recent(p.ID, time.Now()):
		return media.P2P
	case p.Mobile:
		medium := s.Direct().PhoneMedium(ctx, p)
		if medium == media.P2P {
			s.arrivals.saw(p.ID, time.Now())
		}
		// Sem o agente o dizer, vale o que valia: um pedido do gateway vem marcado.
		return cmp.Or(medium, media.Network)
	case s.Direct().Arrived(ctx, p):
		s.arrivals.saw(p.ID, time.Now())
		return media.P2P
	}
	// Por exemplo por IPv6, que a ponte do Docker mostra com este endereco: nao se
	// sabe de onde vem, e nao pode valer como rede local.
	return media.Gateway
}

// mediumFor e Medium para quem ainda so traz um token. So se pergunta ao agente
// por quem provou ter um emparelhamento; sem token valido, o pedido vai ser
// recusado de qualquer maneira.
func (s *Gate) mediumFor(ctx context.Context, r *http.Request, token string) string {
	medium := mediumOf(r)
	if medium != "" && medium != bridged {
		return medium
	}
	p, ok := s.holder(ctx, token)
	if !ok {
		return media.Gateway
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

const headerChannel = "X-Bindnet-Channel"

// PeerMedium e Medium para a API entre nos, onde o nginx diz a entrada em
// X-Bindnet-Channel e o endereco em X-Forwarded-For. Aqui ha regras proprias do
// gateway, por isso de um celular trazido pelo agente quer-se o meio certo: sem o
// agente o dizer e "", que quem chama recusa.
func (s *Gate) PeerMedium(ctx context.Context, r *http.Request, p model.Pairing) string {
	ip := net.ParseIP(protocol.RequestSource(r))
	switch {
	case ip == nil || r.Header.Get(headerChannel) != "direct":
		return media.Gateway // tambem quando o nginx nao disse por onde entrou
	case netaddr.IsHostOwn(ip) || media.Bridge(ip.String()):
		if p.Mobile {
			return s.Direct().PhoneMedium(ctx, p)
		}
		return s.arrivedBy(ctx, p, "")
	}
	return media.Of(ip.String())
}
