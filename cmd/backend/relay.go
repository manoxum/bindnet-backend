package main

import (
	"context"
	"net/http"
	"time"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/meshrelay"
	"bindnet/backend/internal/meshrelay/panel"
	"bindnet/backend/internal/meshtunnel"
	"bindnet/backend/internal/pairing"
)

// wireRelay liga a repartilha A->B->C e devolve o backend com ela a frente. Cada
// mudanca nos emparelhamentos confere logo os pedidos em curso; o ciclo curto
// apanha as validades que acabam sozinhas.
func wireRelay(mux *http.ServeMux, admin *auth.Administrator, pairings *pairing.Service, tunnels *meshtunnel.Service, aud *audit.Client) http.Handler {
	relay := meshrelay.New(pairings, tunnels.OwnerPath)
	panel.RegisterRoutes(mux, admin, pairings, relay, aud)
	pairings.AfterChange(func() { relay.Recheck(context.Background()) })
	go relay.Run(context.Background(), 5*time.Second)
	return relay.Wrap(mux)
}
