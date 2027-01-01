package path

import (
	"context"
	"net"
	"net/netip"
	"strings"
)

// carrier e a rede das VPN como o Tailscale (e dos operadores).
var carrier = netip.MustParsePrefix("100.64.0.0/10")

// Of e o caminho de um canal: o endereco https:// de um gateway ou host:porta.
func Of(channel string) string {
	if strings.HasPrefix(channel, "https://") {
		return Gateway
	}
	host, _, err := net.SplitHostPort(channel)
	if err != nil {
		return Opened
	}
	return Source(host)
}

// Source e o caminho de quem chega de ip; sem ip, foi o gateway que o trouxe.
func Source(ip string) string {
	at, err := netip.ParseAddr(ip)
	at = at.Unmap()
	switch {
	case ip == "":
		return Gateway
	case err != nil || at.IsPrivate() || at.IsLoopback() || at.IsLinkLocalUnicast():
		return LAN
	case carrier.Contains(at):
		return VPN
	}
	return Internet
}

// Direct e o de uma ligacao feita pelo proprio Bindnet: sem endereco, passa por outros nos.
func Direct(at netip.AddrPort) string {
	if at.IsValid() {
		return P2P
	}
	return Mesh
}

type arrival struct{}

// Arriving marca os pedidos que chegam por uma ligacao kind, e Arrived le-o ("" se nada o disse).
func Arriving(ctx context.Context, kind string) context.Context {
	return context.WithValue(ctx, arrival{}, kind)
}

func Arrived(ctx context.Context) string {
	kind, _ := ctx.Value(arrival{}).(string)
	return kind
}
