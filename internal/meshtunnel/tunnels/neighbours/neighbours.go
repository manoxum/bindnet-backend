// Package neighbours decide que vizinhos da rede nao podem usar os tuneis deste no.
package neighbours

import (
	"net"
	"slices"
	"strings"
)

// O tunel leva o token deste no, por isso so serve este computador, os seus
// contentores e os clientes do seu hotspot. Um vizinho da rede (ou outro Bindnet)
// que lhe apontasse o nome usaria o servico de outro no sem o dono o saber.

// List sao os enderecos recusados e os que passam apesar disso. Refused
// leva IPs de pares e as redes locais deste computador; Own os IPs dele.
type List struct {
	Own     []string
	Refused []string
}

// New parte dos IPs de rede deste computador e dos canais dos pares. O
// hotspot fica de fora: os clientes dele usam os tuneis.
func New(addresses []string, hotspot string, peerIPs []string) List {
	n := List{}
	for _, address := range addresses {
		ip := net.ParseIP(address).To4()
		if ip == nil || ip.IsLoopback() || address == hotspot {
			continue
		}
		n.Own = append(n.Own, ip.String())
		// O worker so da os IPs, sem mascara: assume-se a rede /24, a comum.
		n.Refused = append(n.Refused, ip.Mask(net.CIDRMask(24, 32)).String()+"/24")
	}
	for _, address := range peerIPs {
		if ip := net.ParseIP(address).To4(); ip != nil && !ip.IsLoopback() && !slices.Contains(n.Own, ip.String()) {
			n.Refused = append(n.Refused, ip.String())
		}
	}
	for _, list := range []*[]string{&n.Own, &n.Refused} {
		slices.Sort(*list)
		*list = slices.Compact(*list)
	}
	return n
}

// Rules sao as linhas do nginx, por ordem: a primeira que serve decide.
func (n List) Rules() string {
	var body strings.Builder
	for _, address := range n.Own {
		body.WriteString("    allow " + address + ";\n")
	}
	for _, address := range n.Refused {
		body.WriteString("    deny " + address + ";\n")
	}
	return body.String()
}
