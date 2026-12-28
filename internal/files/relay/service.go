package relay

import (
	"context"

	"bindnet/backend/internal/files/relay/hub"
	"bindnet/backend/internal/files/storage"
)

// Service junta aos ficheiros guardados as partilhas servidas em fluxo a
// partir do browser de quem partilha.
type Service struct {
	*storage.Service
	relay *hub.Hub
	// Removed e Published avisam quem guarda uma partilha (a pasta do servidor); podem ser nil.
	Removed   func(ctx context.Context, id string) error
	Published func(ctx context.Context, id string, enabled bool) error
}

// Hub e o relay, para quem serve partilhas do lado do backend.
func (s *Service) Hub() *hub.Hub { return s.relay }

func NewService(svc *storage.Service) *Service { return &Service{Service: svc, relay: hub.New()} }
