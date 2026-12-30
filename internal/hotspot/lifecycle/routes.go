package lifecycle

import (
	"context"
	"database/sql"
	"net/http"
	"strings"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/hotspot/connected"
	"bindnet/backend/internal/hotspot/store/settings"
	"bindnet/backend/internal/workerapi"
)

// RegisterRoutes agrupa as quatro rotas que mexem no
// servico AP de verdade (ligar, parar, reaplicar configuracao e
// destravar a placa), separadas das rotas de leitura/configuracao em
// panel/routes.go porque compartilham tres decisoes que nenhuma outra rota
// do painel tem:
//
//  1. contexto proprio (detachedHotspotContext) - elas derrubam a rede
//     de quem as pediu;
//  2. cliente lento do worker (workerapi.Client.Slow) - passam pelo
//     stop_service do entrypoint.sh, que estoura os 15s padrao;
//  3. a intencao do admin (_DESIRED_STATE) e gravada ANTES da acao, pra
//     o loop de reconciliacao nunca desfazer o que foi pedido.
//
// Chamada por panel.RegisterRoutes (panel/routes.go).
func RegisterRoutes(mux *http.ServeMux, worker *workerapi.Client, admin *auth.Administrator, audit *audit.Client, db *sql.DB) {
	mux.HandleFunc("POST /api/hotspot/apply", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		if err := Apply(db, worker); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("POST /api/hotspot/start", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		if status, err := Start(db, worker); err != nil {
			http.Error(w, err.Error(), status)
			return
		}
		username, _ := auth.SessionUser(r, admin)
		audit.Record(context.WithoutCancel(r.Context()), "hotspot_started", username, nil)
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("POST /api/hotspot/stop", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		problems, err := Stop(db, worker)
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		username, _ := auth.SessionUser(r, admin)
		audit.Record(context.WithoutCancel(r.Context()), "hotspot_stopped", username, nil)
		if len(problems) > 0 {
			http.Error(w, "hotspot marcado como parado, mas com falhas: "+strings.Join(problems, "; "), http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("POST /api/hotspot/recover-wifi", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := detachedHotspotContext()
		defer cancel()

		iface, err := connected.WifiInterface(ctx, db)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		// Destravar a placa e sempre uma parada: sem gravar a intencao, o
		// loop de reconciliacao religaria o hotspot em cima da placa que
		// acabamos de devolver ao NetworkManager.
		if err := settings.SetDesiredState(ctx, db, false); err != nil {
			http.Error(w, "falha ao gravar a intencao de parar o hotspot: "+err.Error(), http.StatusInternalServerError)
			return
		}
		problems := recoverWifiAdapter(ctx, worker, iface)
		username, _ := auth.SessionUser(r, admin)
		audit.Record(ctx, "wifi_adapter_recovered", username, map[string]any{"interface": iface})
		if len(problems) > 0 {
			http.Error(w, "placa recuperada, mas com falhas: "+strings.Join(problems, "; "), http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}
