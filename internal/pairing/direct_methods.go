package pairing

import (
	"context"
	"errors"
	"iter"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing/access"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/reverse"
	"bindnet/backend/internal/pairing/sealed"
	"bindnet/backend/internal/pairing/ways"
)

// Os caminhos ate aos servicos e a API de outro no, sempre pela mesma ordem:
// rede local, internet direta, gateway. Quem os usa esta em peer_calls.go.

// Direct leva pedidos pela internet direta (ver meshdirect).
type Direct = node.Direct

// ErrNoDirect: sem internet direta agora, e nada chegou a sair.
var ErrNoDirect = node.ErrNoDirect

// Sent diz se um pedido ao outro no chegou a ter ligacao.
type Sent = protocol.Sent

// SetDirect liga a internet direta.
func (s *Service) SetDirect(direct Direct) { s.e.Node.SetDirect(direct) }

// Direct devolve a internet direta.
func (s *Service) Direct() Direct { return s.e.Node.Direct() }

// Path e um caminho cifrado ate a API do outro no (ver ways).
type Path = ways.Path

// PeerPaths da os caminhos para a API do outro no, a medida que sao precisos.
// Acrescente o sufixo a Base (por exemplo "/<id>/files/shared").
func (s *Service) PeerPaths(ctx context.Context, p Pairing) iter.Seq[Path] {
	return s.e.Node.Ways.Paths(ctx, p, nil)
}

// NoPath diz porque PeerPaths nao deu nenhum caminho.
func NoPath(p Pairing) error {
	if p.PeerCA == "" {
		return sealed.ErrNoCA
	}
	return errors.New("nenhum canal do outro Bindnet responde")
}

// Carry leva um pedido ao servico host de p pelo primeiro caminho que abrir.
func (s *Service) Carry(p Pairing, host string, r *http.Request) (*http.Response, error) {
	return s.e.Node.Carry(p, host, r)
}

// WatchNetwork deixa de usar as ligacoes de uma rede de que este computador saiu.
func (s *Service) WatchNetwork(ctx context.Context, every time.Duration) {
	s.e.Node.Ways.Watch(ctx, every)
}

// Held e o que se autorizou a uma ligacao que fica aberta (ver access.Held).
type Held = access.Held

// Admit autoriza um pedido a um servico deste no e diz o que autorizou.
func (s *Service) Admit(ctx context.Context, r *http.Request) (Held, bool) {
	return s.e.Gate.Admit(ctx, r)
}

// Holds diz se isso ainda vale.
func (s *Service) Holds(ctx context.Context, h Held) (bool, error) { return s.e.Gate.Holds(ctx, h) }

// GrantedByGateway sao os servicos que p pode usar agora pelo gateway.
func (s *Service) GrantedByGateway(ctx context.Context, p Pairing) ([]string, error) {
	return s.e.Gate.Granted(ctx, p, media.Gateway)
}

// Tunnels sao os fios que outros nos abriram ate este pelo gateway.
type Tunnels = ways.Tunnels

// Tunnels devolve-os.
func (s *Service) Tunnels() *Tunnels { return &s.e.Node.Tunnels }

// O fio de bytes pelo gateway (ver sealed.Stream).
const (
	SealedUpgrade = sealed.Upgrade
	SealedSuffix  = sealed.Suffix
)

// ErrOld: o outro no e antigo e so aceitaria o gateway com o conteudo a vista.
var ErrOld = ways.ErrOld

// ErrUnreachable: nenhum caminho abriu e nada do pedido chegou a sair.
var ErrUnreachable = ways.ErrUnreachable

// Refusing marca como final qualquer recusa escrita em w (ver protocol.Refusing).
func Refusing(w http.ResponseWriter, r *http.Request, p Pairing) http.ResponseWriter {
	return protocol.Refusing(w, r, p)
}

// RequestMedium e o meio por onde chegou um pedido do no p a API entre nos
// (/api/mesh/pairing/{id}/...), para o comparar com os meios aceites.
func (s *Service) RequestMedium(ctx context.Context, r *http.Request, p Pairing) string {
	return s.e.Gate.PeerMedium(ctx, r, p)
}

// Tunnelled diz se um pedido a API entre nos chegou por dentro de um fio (ver ways.Tunnels).
func (s *Service) Tunnelled(r *http.Request) bool {
	return s.e.Node.Tunnels.Medium(protocol.RequestSource(r), r.Header.Get("X-Original-Port")) != ""
}

// StartBehind mostra este no aos Bindnets que upstream encontrar acima dele, e mantem
// ligacoes abertas nos que nao conseguem ligar para ca (ver behind).
func (s *Service) StartBehind(ctx context.Context, upstream Locator, version, minCompatible string) {
	s.e.Behind.Upstream, s.e.Behind.Version, s.e.Behind.MinCompatible = upstream, version, minCompatible
	s.e.Node.AfterChange(func() { s.e.Behind.Prune(ctx) })
	go s.e.Behind.Run(ctx)
	go s.e.Meet.Run(ctx)
}

// PublicAddress e o «Endereço P2P» deste computador ("" com a internet direta desligada).
func (s *Service) PublicAddress(ctx context.Context) (string, error) { return s.e.Meet.Address(ctx) }

// Linked diz se ha uma ligacao direta aberta a este no, sem gateway nem agente (ver meet).
func (s *Service) Linked(id string) bool { return s.e.Meet.Up(id) }

// Opened diz se o outro no abriu ligacoes ate este, por nao se chegar la deste lado.
func (s *Service) Opened(id string) bool { return s.e.Node.Ways.Opened(id) }

// Announced sao os nos por emparelhar que se anunciaram a este.
func (s *Service) Announced() []Announcement {
	found := []Announcement{}
	for _, link := range s.e.Node.Ways.Reverse.Links() {
		found = append(found, Announcement{Address: reverse.Channel(link.Fingerprint), Hello: link.Hello})
	}
	return found
}

// Announcement e o canal e o que um no disse de si, sem prova nenhuma.
type Announcement struct {
	Address string
	reverse.Hello
}

// ReversedFor diz se se chegou ha pouco a este no pelas ligacoes que ele abre.
func (s *Service) ReversedFor(id string) bool {
	return s.e.Node.Ways.Reverse.Within(id, time.Minute)
}
