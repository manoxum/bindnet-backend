package pairing

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/node"
	"bindnet/backend/internal/pairing/protocol"
)

// Entrada unica para falar com os servicos e a API de outro no por todos os
// caminhos, pela mesma ordem: rede local, internet direta, gateway.

// Direct leva pedidos pela internet direta (ver meshdirect).
type Direct = node.Direct

// ErrNoDirect: sem internet direta agora, e nada chegou a sair.
var ErrNoDirect = node.ErrNoDirect

// SetDirect liga a internet direta.
func (s *Service) SetDirect(direct Direct) { s.e.Node.SetDirect(direct) }

// Direct devolve a internet direta.
func (s *Service) Direct() Direct { return s.e.Node.Direct() }

// Path e um caminho ate a API do outro no; Over, quando existe, e quem leva os
// pedidos (senao, o cliente de quem chama).
type Path struct {
	Base string
	Over http.RoundTripper
}

type overDirect struct {
	direct Direct
	p      Pairing
}

func (o overDirect) RoundTrip(r *http.Request) (*http.Response, error) {
	return o.direct.RoundTrip(o.p, r)
}

// PeerPaths devolve, por ordem, os caminhos para a API do outro no. Acrescente
// o sufixo a Base (por exemplo "/<id>/files/shared").
func (s *Service) PeerPaths(p Pairing) []Path {
	lan, gateways := s.channels(p)
	var paths []Path
	add := func(channels []string) {
		for _, channel := range channels {
			if base := netaddr.Base(channel, s.e.Node.PanelPort); base != "" {
				paths = append(paths, Path{Base: base})
			}
		}
	}
	add(lan)
	if !p.Mobile {
		paths = append(paths, Path{Base: "https://" + DirectDomain + "/_bindnet/pairing", Over: overDirect{s.Direct(), p}})
	}
	add(gateways)
	return paths
}

func (s *Service) channels(p Pairing) (lan, gateways []string) {
	for _, channel := range netaddr.Ordered(p) {
		if strings.HasPrefix(channel, "https://") {
			gateways = append(gateways, channel)
		} else {
			lan = append(lan, channel)
		}
	}
	return lan, gateways
}

// DialAny abre uma ligacao de bytes ao outro no, a /{id}{suffix} da API entre
// nos, pelo primeiro caminho que servir.
func (s *Service) DialAny(ctx context.Context, p Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	lan, gateways := s.channels(p)
	failures := []error{}
	try := func(open func() (io.ReadWriteCloser, error)) io.ReadWriteCloser {
		if ctx.Err() != nil {
			return nil
		}
		stream, err := open()
		if err != nil {
			failures = append(failures, err)
			return nil
		}
		return stream
	}
	over := func(channels []string) io.ReadWriteCloser {
		for _, channel := range channels {
			if stream := try(func() (io.ReadWriteCloser, error) {
				return protocol.Upgrade(ctx, channel, s.e.Node.PanelPort, p, suffix, name, patience)
			}); stream != nil {
				return stream
			}
		}
		return nil
	}
	direct := func() (io.ReadWriteCloser, error) {
		conn, err := s.Direct().Dial(ctx, p)
		if err != nil {
			return nil, err
		}
		return protocol.UpgradeOver(ctx, conn, p, suffix, name, patience)
	}
	if stream := over(lan); stream != nil {
		return stream, nil
	}
	if !p.Mobile {
		if stream := try(direct); stream != nil {
			return stream, nil
		}
	}
	if stream := over(gateways); stream != nil {
		return stream, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(failures) == 0 {
		return nil, ErrNotLive
	}
	return nil, errors.Join(failures...)
}

// RequestMedium e o meio por onde chegou um pedido do no p a API entre nos
// (/api/mesh/pairing/{id}/...), para o comparar com os meios aceites.
func (s *Service) RequestMedium(ctx context.Context, r *http.Request, p Pairing) string {
	return s.e.Gate.PeerMedium(ctx, r, p)
}
