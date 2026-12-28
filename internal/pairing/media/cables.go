package media

import (
	"net/netip"
	"slices"
	"sync"
)

// Cable e uma rede deste computador que passa por um cabo USB ou por
// Bluetooth. So o agente a ve: o backend corre noutra rede (Docker).
type Cable struct {
	Net  netip.Prefix `json:"net"`
	Kind string       `json:"kind"`
}

var cables struct {
	mu    sync.Mutex
	known []Cable
	// bridges: enderecos do computador nas redes dos contentores.
	bridges []string
}

// Learn guarda as redes por cabo que o agente viu agora.
func Learn(known []Cable) {
	cables.mu.Lock()
	defer cables.mu.Unlock()
	cables.known = known
}

// LearnBridges guarda os enderecos do computador nas redes dos contentores.
func LearnBridges(addresses []string) {
	cables.mu.Lock()
	defer cables.mu.Unlock()
	cables.bridges = addresses
}

// Bridge: o endereco e deste computador visto de um contentor. O nginx ve assim
// o que o agente lhe entrega, mas tambem outras ligacoes: so o agente sabe quais.
func Bridge(address string) bool {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return false
	}
	cables.mu.Lock()
	defer cables.mu.Unlock()
	return slices.ContainsFunc(cables.bridges, func(own string) bool {
		known, err := netip.ParseAddr(own)
		return err == nil && known.Unmap() == ip.Unmap()
	})
}

// Of diz por que meio chegou um pedido vindo deste endereco.
func Of(address string) string {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return Network
	}
	cables.mu.Lock()
	defer cables.mu.Unlock()
	for _, cable := range cables.known {
		if cable.Net.Contains(ip.Unmap()) && (cable.Kind == USB || cable.Kind == Bluetooth) {
			return cable.Kind
		}
	}
	return Network
}

// Local diz se o endereco e da rede de casa (ou deste computador), e nao da internet.
func Local(address string) bool {
	ip, err := netip.ParseAddr(address)
	if err != nil {
		return false
	}
	ip = ip.Unmap()
	return ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast()
}
