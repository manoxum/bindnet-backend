// Package meshdirect leva os pedidos a outro computador emparelhado pela
// internet direta, sem passar pelo gateway. O caminho e do agente: este backend
// pede-lhe uma ligacao (agentlink), abre la dentro o TLS com o canal direto do
// outro no, conferido pela CA dele, e envia o token do emparelhamento como em
// qualquer outro caminho. O agente so ve bytes cifrados.
//
// Tudo o que falha antes de o pedido sair devolve pairing.ErrNoDirect: quem
// chama segue pelo caminho seguinte.
package meshdirect

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

// Pairings e o que se pergunta aos emparelhamentos.
type Pairings interface {
	Live(ctx context.Context) ([]pairing.Pairing, error)
	LiveByID(ctx context.Context, id string) (pairing.Pairing, error)
	SignedLive(r *http.Request, id string, body []byte) (pairing.Pairing, error)
	DialPeer(ctx context.Context, p pairing.Pairing, suffix, name string) (io.ReadWriteCloser, error)
	DirectServices(ctx context.Context) (map[string]bool, error)
}

// Service sabe com que nos ha internet direta e mantem-na enquanto e usada.
type Service struct {
	pairings Pairings
	// status e o que o agente ve agora; nil se nao estiver aberto.
	status func() json.RawMessage
	// callable: este no tem gateway por onde os outros o chamem.
	callable func(context.Context) bool
	bridges  agentlink.Bridges

	mu       sync.Mutex
	routes   map[string]*route
	wanted   map[string]time.Time // ultima vez que alguem quis este caminho
	accepted map[string]bool
	readAt   time.Time
}

// New monta o servico.
func New(pairings Pairings, status func() json.RawMessage, callable func(context.Context) bool) *Service {
	return &Service{pairings: pairings, status: status, callable: callable, routes: map[string]*route{}, wanted: map[string]time.Time{}}
}

// acceptedTTL poupa duas consultas a base por pedido; uma mudanca nos
// emparelhamentos ou nos meios esquece logo o que se sabia (Forget).
const acceptedTTL = 2 * time.Second

// Forget volta a perguntar que nos aceitam a internet direta.
func (s *Service) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.readAt = time.Time{}
}

// accepts: os dois nos aceitam os servicos por aqui.
func (s *Service) accepts(ctx context.Context, id string) bool {
	s.mu.Lock()
	known, fresh := s.accepted, time.Since(s.readAt) < acceptedTTL
	s.mu.Unlock()
	if fresh {
		return known[id]
	}
	started := time.Now()
	both, err := s.pairings.DirectServices(ctx)
	if err != nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accepted, s.readAt = both, started
	return both[id]
}

// usable: este par pode usar a internet direta (sem a CA dele nao se saberia
// quem responde).
func (s *Service) usable(ctx context.Context, p pairing.Pairing) bool {
	return !p.Mobile && p.PeerCA != "" && p.SharedKey != "" && s.accepts(ctx, p.ID)
}

// up: o agente tem agora um canal direto com esse no.
func (s *Service) up(id string) bool {
	var seen struct {
		Services map[string][]struct {
			Kind string `json:"kind"`
		} `json:"services"`
	}
	if json.Unmarshal(s.status(), &seen) != nil {
		return false
	}
	for _, link := range seen.Services[id] {
		if link.Kind == media.P2P {
			return true
		}
	}
	return false
}

// Arrived diz se o outro no tem agora ligacoes abertas a este pela internet
// direta. E o agente quem o sabe, e a resposta vem assinada.
func (s *Service) Arrived(ctx context.Context, p pairing.Pairing) bool {
	return s.usable(ctx, p) && agentlink.Serving(ctx, agentlink.KeysOf(p.SharedKey))
}

// PhoneMedium diz por que meio chegam agora, pelo agente, as ligacoes de um
// celular; se forem varios, o mais aberto. "" quando o agente nao o diz: esta
// fechado, e antigo, ou nao traz nada dele.
func (s *Service) PhoneMedium(ctx context.Context, p pairing.Pairing) string {
	if !p.Mobile || p.SharedKey == "" {
		return ""
	}
	said := agentlink.Arriving(ctx, agentlink.KeysOf(p.SharedKey))
	for _, medium := range []string{media.Gateway, media.P2P, media.Network, media.Bluetooth, media.USB} {
		if said&(1<<slices.Index(agentlink.MediaBits, medium)) != 0 {
			return medium
		}
	}
	return ""
}

// Available diz se um pedido a este no pode ir ja pela internet direta; de
// qualquer modo conta como querer usa-la (ver Run).
func (s *Service) Available(ctx context.Context, p pairing.Pairing) bool {
	if !s.usable(ctx, p) {
		return false
	}
	s.mu.Lock()
	s.wanted[p.ID] = time.Now()
	s.mu.Unlock()
	return s.up(p.ID)
}
