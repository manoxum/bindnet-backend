package relay

import (
	"encoding/json"
	"errors"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/files/relay/hub"
	"bindnet/backend/internal/files/reply"
	"bindnet/backend/internal/files/storage"
)

// RegisterRoutes: partilha por relay do browser (painel, com sessao) e o
// link publico `/api/files/r/<token>` que descarrega sem login.
func RegisterRoutes(mux *http.ServeMux, session func(http.HandlerFunc) http.HandlerFunc, svc *Service, aud *audit.Client, admin *auth.Administrator) {
	registerShareRoutes(mux, session, svc, aud, admin)
	registerTransferRoutes(mux, session, svc)
	mux.HandleFunc("GET /api/files/r/{token}", relayLink(svc, false))
	// Com o nome no fim do caminho: se um intermediario perder o Content-Disposition,
	// o browser ainda guarda o ficheiro com o nome (e tipo) original, nao com o token.
	mux.HandleFunc("GET /api/files/r/{token}/{name...}", relayLink(svc, false))
	// Pelo gateway (Pangolin) so serve o que foi marcado como publico.
	mux.HandleFunc("GET /api/files/pub/r/{token}", relayLink(svc, true))
	mux.HandleFunc("GET /api/files/pub/r/{token}/{name...}", relayLink(svc, true))
	// Escrever a senha (?unlock=1) e levar so alguns de uma pasta, num .zip.
	mux.HandleFunc("POST /api/files/r/{token}", relayLink(svc, false))
	mux.HandleFunc("POST /api/files/pub/r/{token}", relayLink(svc, true))
}

// registerShareRoutes: criar, listar, publicar e retirar partilhas (painel).
func registerShareRoutes(mux *http.ServeMux, session func(http.HandlerFunc) http.HandlerFunc, svc *Service, aud *audit.Client, admin *auth.Administrator) {
	mux.HandleFunc("GET /api/files/relay/shares", session(func(w http.ResponseWriter, r *http.Request) {
		list := svc.relay.List()
		rules, err := svc.Links.All(r.Context())
		if err != nil {
			reply.JSON(w, nil, err)
			return
		}
		for i := range list {
			rule := rules[list[i].Token]
			list[i].Locked, list[i].ExpiresAt = rule.Locked(), rule.Expires
			list[i].PublicURL = svc.PublicURL(r.Context(), "r/"+list[i].Token, list[i].PublicLink)
		}
		reply.JSON(w, list, nil)
	}))
	mux.HandleFunc("POST /api/files/relay/shares/{id}/public", session(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Enabled bool `json:"enabled"`
		}
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 512)).Decode(&req) != nil {
			http.Error(w, "corpo invalido", http.StatusBadRequest)
			return
		}
		if req.Enabled && svc.GatewayURL(r.Context()) == "" {
			http.Error(w, "configure primeiro o gateway da malha (link Pangolin) em Bindnets", http.StatusConflict)
			return
		}
		if !svc.relay.SetPublic(r.PathValue("id"), req.Enabled) {
			http.NotFound(w, r)
			return
		}
		if svc.Published != nil {
			if err := svc.Published(r.Context(), r.PathValue("id"), req.Enabled); err != nil {
				reply.JSON(w, nil, err)
				return
			}
		}
		username, _ := auth.SessionUser(r, admin)
		aud.Record(r.Context(), "file_relay_public_link_set", username, map[string]any{"id": r.PathValue("id"), "enabled": req.Enabled})
		reply.JSON(w, map[string]bool{"enabled": req.Enabled}, nil)
	}))
	mux.HandleFunc("POST /api/files/relay/shares", session(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ClientID string `json:"clientId"`
			// ID e Token: so para retomar uma partilha guardada pelo browser.
			ID      string      `json:"id"`
			Token   string      `json:"token"`
			Name    string      `json:"name"`
			Kind    string      `json:"kind"`
			Entries []hub.Entry `json:"entries"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
			http.Error(w, "corpo invalido", http.StatusBadRequest)
			return
		}
		share, err := svc.relay.RegisterRestore(req.ClientID, req.ID, req.Token, req.Name, req.Kind, req.Entries)
		restored := req.ID != ""
		status := http.StatusBadRequest
		switch {
		case errors.Is(err, hub.ErrClaimed):
			status = http.StatusConflict
		case errors.Is(err, hub.ErrGone):
			status = http.StatusGone
		}
		if err == nil && !restored {
			username, _ := auth.SessionUser(r, admin)
			aud.Record(r.Context(), "file_relay_shared", username, map[string]any{"name": share.Name, "kind": share.Kind, "items": share.Items, "size": share.SizeBytes})
			svc.LogHistory(storage.HistoryRow{Direction: "sent", Kind: share.Kind, Name: share.Name, Size: share.SizeBytes, Items: share.Items, Status: "shared"})
		}
		reply.JSONStatus(w, share, err, status)
	}))
	// A aba dona voltou a percorrer a pasta: trocar a lista, mantendo o link.
	mux.HandleFunc("PUT /api/files/relay/shares/{id}", session(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ClientID string      `json:"clientId"`
			Entries  []hub.Entry `json:"entries"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&req); err != nil {
			http.Error(w, "corpo invalido", http.StatusBadRequest)
			return
		}
		share, err := svc.relay.Update(req.ClientID, r.PathValue("id"), req.Entries)
		status := http.StatusBadRequest
		switch {
		case errors.Is(err, hub.ErrClaimed):
			status = http.StatusConflict
		case errors.Is(err, hub.ErrGone):
			status = http.StatusGone
		}
		reply.JSONStatus(w, share, err, status)
	}))
	mux.HandleFunc("DELETE /api/files/relay/shares/{id}", session(func(w http.ResponseWriter, r *http.Request) {
		// Primeiro o que esta guardado: senao voltava no proximo arranque.
		if svc.Removed != nil {
			if err := svc.Removed(r.Context(), r.PathValue("id")); err != nil {
				reply.JSON(w, nil, err)
				return
			}
		}
		// A regra do link fica: um aparelho que ainda guarde esta partilha podia repo-la, e voltava sem senha.
		if !svc.relay.Remove(r.PathValue("id")) {
			http.NotFound(w, r)
			return
		}
		reply.JSON(w, map[string]string{"id": r.PathValue("id")}, nil)
	}))
}
