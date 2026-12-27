package channel

import (
	"sync"

	"bindnet/backend/internal/files/storage"
	"bindnet/backend/internal/pairing"
)

// Channel fala com o outro no: assina os pedidos que saem e confere os que
// chegam.
type Channel struct {
	Store   *storage.Service
	Pairing *pairing.Service
	// sealed guarda um cliente TLS por CA de no (ver sealedBase).
	sealed sync.Map
}

func New(svc *storage.Service, p *pairing.Service) *Channel { return &Channel{Store: svc, Pairing: p} }
