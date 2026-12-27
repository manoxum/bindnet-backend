package main

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/meshdirect"
	"bindnet/backend/internal/meshlive"
	"bindnet/backend/internal/meshrelay"
	"bindnet/backend/internal/meshrelay/panel"
	"bindnet/backend/internal/meshtunnel/entrances"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/remotecontrol"
)

// wireRelay liga a repartilha A->B->C e as ligacoes que outros nos deixam abertas nos
// servicos deste, e devolve o backend com elas a frente. Cada mudanca nos
// emparelhamentos confere logo os pedidos em curso; o ciclo curto apanha o que muda
// sem ninguem avisar (validades, servicos que saem da malha).
func wireRelay(mux *http.ServeMux, admin *auth.Administrator, pairings *pairing.Service, aud *audit.Client) http.Handler {
	relay := meshrelay.New(pairings)
	panel.RegisterRoutes(mux, admin, pairings, relay, aud)
	live := meshlive.New(pairings)
	pairings.AfterChange(func() { relay.Recheck(context.Background()) })
	pairings.AfterChange(func() { live.Recheck(context.Background()) })
	go relay.Run(context.Background(), 1500*time.Millisecond)
	go live.Run(context.Background(), time.Second)
	return live.Wrap(relay.Wrap(mux))
}

// wireDirect liga a internet direta entre computadores, que passa pelo agente
// deste computador, e poe a entrada dos tuneis a frente do backend.
func wireDirect(mux *http.ServeMux, db *sql.DB, pairings *pairing.Service, control *remotecontrol.Service, next http.Handler) http.Handler {
	direct := meshdirect.New(pairings, control.Status, func(ctx context.Context) bool {
		gateway, err := entrances.LoadGateway(ctx, db)
		return err != nil || gateway.PublicURL != ""
	})
	pairings.SetDirect(direct)
	pairings.AfterChange(direct.Forget)
	direct.RegisterRoutes(mux)
	go direct.Run(context.Background(), 2*time.Second)
	return direct.Wrap(next)
}
