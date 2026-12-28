package netaddr

import (
	"errors"
	"net"
	"net/netip"
	"strings"
)

// ErrInternetAddress: num IP publico so atende um servidor aberto de proposito; o «Endereço
// P2P» procura-se de outra maneira (ver meet).
var ErrInternetAddress = errors.New("nesse endereço de internet não responde nenhum Bindnet. " +
	"Se o outro computador mostrar um «Endereço P2P», copie-o tal como lá está, com a porta; também serve o endereço https:// do gateway dele ou, na mesma rede, o IP local e a porta, por exemplo 192.168.1.20:8531")

// usualPort e a porta da descoberta de um Bindnet. Com ela, um IP publico pode ser o de
// um servidor que a pessoa abriu de proposito; com outra, e o endereco P2P.
const usualPort = "8531"

// carrier e a rede dos operadores e das VPN: nao e da internet aberta.
var carrier = netip.MustParsePrefix("100.64.0.0/10")

// OnInternet: o canal e o IP publico e a porta de alguem.
func OnInternet(channel string) bool {
	host, _, err := net.SplitHostPort(channel)
	if err != nil || strings.HasPrefix(channel, "https://") {
		return false
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !carrier.Contains(ip)
}

// P2PAddress: o canal e o endereco que um computador mostra a internet (o do STUN), e nao o de um Bindnet.
func P2PAddress(channel string) bool {
	return OnInternet(channel) && !strings.HasSuffix(channel, ":"+usualPort)
}
