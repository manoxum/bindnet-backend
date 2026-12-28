package netaddr

import (
	"errors"
	"net"
	"net/netip"
	"strings"
)

// ErrInternetAddress: o «Endereço P2P» parece-se com o da rede, mas por ele so se encontram
// dois agentes ja apresentados; a API de emparelhamento nunca la responde.
var ErrInternetAddress = errors.New("este é um endereço de internet (como o «Endereço P2P»), e por ele não se pode pedir o emparelhamento. " +
	"Escreva o endereço https:// do gateway do outro Bindnet, que ele mostra em Bindnets, na sua própria página; na mesma rede, escreva o IP local e a porta dele, por exemplo 192.168.1.20:8531")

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

// P2PAddress: o canal e o endereco que um agente mostra a internet, e nao o de um Bindnet.
func P2PAddress(channel string) bool {
	return OnInternet(channel) && !strings.HasSuffix(channel, ":"+usualPort)
}
