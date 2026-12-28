package firstrun

import (
	"net"
	"net/http"
	"net/netip"

	"bindnet/backend/internal/platform/config"
)

// trustedNet e a rede extra de onde o assistente aceita pedidos: no Docker Desktop (macOS)
// os de uma porta publicada so em 127.0.0.1 chegam da maquina virtual, tipicamente
// 192.168.65.0/24. Vazia por omissao: no Linux essa gama pode ser a rede local.
func trustedNet(address netip.Addr) bool {
	network, err := netip.ParsePrefix(config.Getenv("SETUP_TRUSTED_NET", ""))
	return err == nil && network.Contains(address)
}

// loopbackHost diz se o nome pedido e deste computador. Um dominio de fora
// apontado para 127.0.0.1 (DNS rebinding) chega com o seu proprio nome.
func loopbackHost(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	return host == "localhost" || host == "127.0.0.1"
}

// localPeer confere o endereco da ligacao, nunca um cabecalho. A porta do
// assistente so e publicada em 127.0.0.1; de la os pedidos chegam por loopback
// (sem contentores) ou pelo proprio computador visto da rede interna.
func localPeer(remote string) bool {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return false
	}
	address, err := netip.ParseAddr(host)
	if err != nil {
		return false
	}
	address = address.Unmap()
	return address.IsLoopback() || host == config.HostAddress() || trustedNet(address)
}

// sameComputer aceita a origem da pagina do assistente: a porta 80 deste
// computador ou a propria porta por onde o pedido chegou.
func sameComputer(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	return origin == "http://localhost" || origin == "http://127.0.0.1" || origin == "http://"+r.Host
}
