package files

import (
	"net/http"
	"testing"

	"bindnet/backend/internal/pairing"
)

// RegisterRoutes nao pode entrar em panico por padroes sobrepostos no
// ServeMux (ex.: /api/files/{id}/download contra /api/files/s/{token}).
func TestRegisterRoutesHasNoConflicts(t *testing.T) {
	RegisterRoutes(http.NewServeMux(), nil, NewService(nil, nil), nil)
}

// As rotas de pares convivem com as do emparelhamento no mesmo ServeMux.
func TestPeerRoutesHaveNoConflicts(t *testing.T) {
	mux := http.NewServeMux()
	pairing.RegisterRoutes(mux, nil, &pairing.Service{}, nil)
	NewPeers(NewService(nil, nil), &pairing.Service{}).RegisterPeerRoutes(mux)
	NewPeers(NewService(nil, nil), &pairing.Service{}).RegisterPanelRoutes(mux, nil, nil)
	RegisterRoutes(mux, nil, NewService(nil, nil), nil)
}
