package stun

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
)

type setting struct {
	Server string `json:"server"`
}

// Address diz por que endereco e porta a internet ve este computador ("" desligado).
type Address func(context.Context) (string, error)

// RegisterRoutes liga a escolha do painel (so com sessao); changed acorda o agente.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB, aud *audit.Client, address Address, changed func()) {
	const path = "/api/remote-control/stun"
	reply := func(w http.ResponseWriter, server string, err error) {
		if err != nil {
			http.Error(w, "falha ao ler ou gravar o servidor STUN", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(setting{server})
	}
	mux.HandleFunc("GET "+path, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		server, err := Load(r.Context(), db)
		reply(w, server, err)
	}))
	mux.HandleFunc("GET "+path+"/address", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		address, err := address(r.Context())
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]string{"address": address})
	}))
	mux.HandleFunc("PUT "+path, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var body setting
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&body) != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		server, err := Clean(body.Server)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		if err = Save(r.Context(), db, server); err == nil {
			changed()
			user, _ := auth.SessionUser(r, admin)
			aud.Record(r.Context(), "remote_control_stun", user, map[string]any{"section": "remote-control", "enabled": server != ""})
		}
		reply(w, server, err)
	}))
}
