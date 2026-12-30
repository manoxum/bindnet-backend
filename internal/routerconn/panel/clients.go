// clients.go: consultas e ações ao vivo no router já configurado (lista de
// clientes, filtro por MAC, corte por IP). Cada chamada abre e fecha a sua
// própria sessão Telnet (connector.run) - nunca uma ligação persistente.
package panel

import (
	"encoding/json"
	"errors"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/routerconn"
	"bindnet/backend/internal/routerconn/huawei"
)

type macFilterEntryRequest struct {
	MAC   string `json:"mac"`
	Allow bool   `json:"allow"`
}

// enableAllowListRequest: expectedEntries tem de ser exatamente a lista que
// o painel mostrou ao operador na última leitura de GET /mac-filter - é a
// confirmação exigida antes de ligar o modo "só os permitidos" (ver
// huawei.EnableAllowListMode, nunca às cegas).
type enableAllowListRequest struct {
	ExpectedEntries []string `json:"expectedEntries"`
}

type blockRequest struct {
	IP    string `json:"ip"`
	Block bool   `json:"block"`
}

func registerClientRoutes(mux *http.ServeMux, admin *auth.Administrator, conn huawei.Connector, auditClient *audit.Client) {
	mux.HandleFunc("GET /api/router/clients", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		clients, err := conn.ListClients(r.Context())
		if err != nil {
			writeRouterError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(clients)
	}))

	mux.HandleFunc("GET /api/router/mac-filter", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		state, err := conn.ListMacFilter(r.Context())
		if err != nil {
			writeRouterError(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(state)
	}))

	mux.HandleFunc("POST /api/router/mac-filter/entries", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var req macFilterEntryRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		if err := conn.SetMacFilterEntry(r.Context(), req.MAC, req.Allow); err != nil {
			writeRouterError(w, err)
			return
		}
		username, _ := auth.SessionUser(r, admin)
		auditClient.Record(r.Context(), "router_mac_filter_entry_changed", username, map[string]any{"mac": req.MAC, "allow": req.Allow})
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("POST /api/router/mac-filter/enable-allow", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var req enableAllowListRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		if err := conn.EnableAllowListMode(r.Context(), req.ExpectedEntries); err != nil {
			writeRouterError(w, err)
			return
		}
		username, _ := auth.SessionUser(r, admin)
		auditClient.Record(r.Context(), "router_allow_list_enabled", username, map[string]any{"entries": len(req.ExpectedEntries)})
		w.WriteHeader(http.StatusNoContent)
	}))

	mux.HandleFunc("POST /api/router/block", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var req blockRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		if err := conn.SetFirewallBlock(r.Context(), req.IP, req.Block); err != nil {
			writeRouterError(w, err)
			return
		}
		username, _ := auth.SessionUser(r, admin)
		auditClient.Record(r.Context(), "router_firewall_block_changed", username, map[string]any{"ip": req.IP, "block": req.Block})
		w.WriteHeader(http.StatusNoContent)
	}))
}

// writeRouterError traduz os erros fechados do conector no código HTTP
// certo - nunca expõe texto do router em bruto para além da mensagem já
// sem a senha (ver huawei.redactErr).
func writeRouterError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, huawei.ErrNotConfigured):
		http.Error(w, err.Error(), http.StatusConflict)
	case errors.Is(err, huawei.ErrCommandFailed):
		http.Error(w, err.Error(), http.StatusBadGateway)
	case errors.Is(err, routerconn.ErrBusy):
		http.Error(w, err.Error(), http.StatusConflict)
	default:
		http.Error(w, err.Error(), http.StatusBadGateway)
	}
}
