// credentials.go: ver e gravar o router guardado. A senha nunca volta pela
// API (regra do AGENTS.md); qualquer campo ausente no PUT mantém o valor
// atual, para o painel poder trocar só a senha, ou só o endereço, sem
// reenviar tudo.
package panel

import (
	"encoding/json"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/routerconn"
)

type credentialsResponse struct {
	Configured bool   `json:"configured"`
	Host       string `json:"host,omitempty"`
	Port       int    `json:"port,omitempty"`
	Username   string `json:"username,omitempty"`
}

// credentialsRequest: um ponteiro nulo (campo ausente no JSON) mantém o que
// já estava guardado; só um valor presente substitui.
type credentialsRequest struct {
	Host     *string `json:"host"`
	Port     *int    `json:"port"`
	Username *string `json:"username"`
	Password *string `json:"password"`
}

func registerCredentialsRoutes(mux *http.ServeMux, admin *auth.Administrator, store routerconn.Store, auditClient *audit.Client) {
	mux.HandleFunc("GET /api/router/credentials", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		creds, ok, err := store.Get(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(credentialsResponse{Configured: ok, Host: creds.Host, Port: creds.Port, Username: creds.Username})
	}))

	mux.HandleFunc("PUT /api/router/credentials", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var req credentialsRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		current, hadCreds, err := store.Get(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		merged, err := mergeCredentials(current, hadCreds, req)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err := store.Save(r.Context(), merged); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		username, _ := auth.SessionUser(r, admin)
		auditClient.Record(r.Context(), "router_credentials_saved", username, map[string]any{"host": merged.Host})
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(credentialsResponse{Configured: true, Host: merged.Host, Port: merged.Port, Username: merged.Username})
	}))
}

// mergeCredentials aplica só os campos presentes no pedido por cima do que já
// estava guardado. Na primeira configuração (hadCreds=false) todos - host,
// porta, utilizador e senha - têm de vir no pedido: não há o que manter.
func mergeCredentials(current routerconn.Credentials, hadCreds bool, req credentialsRequest) (routerconn.Credentials, error) {
	merged := current
	if req.Host != nil {
		merged.Host = *req.Host
	}
	if req.Port != nil {
		merged.Port = *req.Port
	}
	if req.Username != nil {
		merged.Username = *req.Username
	}
	// Senha vazia mantém a atual, como os outros segredos do painel.
	if req.Password != nil && *req.Password != "" {
		merged.Password = *req.Password
	}
	if !hadCreds && (req.Host == nil || req.Port == nil || req.Username == nil || req.Password == nil || *req.Password == "") {
		return routerconn.Credentials{}, errFirstSaveIncomplete
	}
	return merged, nil
}
