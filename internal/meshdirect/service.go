// Package meshdirect leva os pedidos aos servicos de outros computadores
// emparelhados. O nginx deste no entrega-lhe os pedidos (Wrap), pairing.Carry
// escolhe o caminho e cifra-os; daqui sai a internet direta, que e do agente (este
// backend pede-lhe um fio de bytes, agentlink), e a entrada de quem vem pelo
// gateway (sealed.go). Quem leva os bytes nunca os sabe ler.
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
	RefuseEnded(w http.ResponseWriter, r *http.Request, id string, status int)
	DialPeer(ctx context.Context, p pairing.Pairing, suffix, name string) (io.ReadWriteCloser, error)
	Linked(id string) bool
	DirectServices(ctx context.Context) (map[string]bool, error)
	Carry(p pairing.Pairing, host string, r *http.Request) (*http.Response, error)
	Tunnels() *pairing.Tunnels
	GrantedByGateway(ctx context.Context, p pairing.Pairing) ([]string, error)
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
	wanted   map[string]time.Time // ultima vez que alguem quis este caminho
	accepted map[string]bool
	readAt   time.Time
	pairs    map[string]kept // emparelhamentos vivos ja lidos
}

type kept struct {
	p  pairing.Pairing
	at time.Time
}

// New monta o servico.
func New(pairings Pairings, status func() json.RawMessage, callable func(context.Context) bool) *Service {
	return &Service{pairings: pairings, status: status, callable: callable, wanted: map[string]time.Time{}}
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
// fechado ou e antigo. Se diz que nao traz nada dele, o celular ligou-se sem o
// agente e o Docker escondeu-lhe o endereco: e a rede local, porque o que vem pelo
// gateway traz a marca do nginx.
func (s *Service) PhoneMedium(ctx context.Context, p pairing.Pairing) string {
	if !p.Mobile || p.SharedKey == "" {
		return ""
	}
	said, answered := agentlink.Arriving(ctx, agentlink.KeysOf(p.SharedKey))
	if !answered {
		return ""
	}
	for _, medium := range []string{media.Gateway, media.P2P, media.Network, media.Bluetooth, media.USB} {
		if said&(1<<slices.Index(agentlink.MediaBits, medium)) != 0 {
			return medium
		}
	}
	return media.Network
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
