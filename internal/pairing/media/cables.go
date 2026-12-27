package media

import (
	"net/netip"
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
}

// Learn guarda as redes por cabo que o agente viu agora.
func Learn(known []Cable) {
	cables.mu.Lock()
	defer cables.mu.Unlock()
	cables.known = known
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
