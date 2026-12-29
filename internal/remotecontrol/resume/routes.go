package resume

import (
	"context"
	"encoding/json"
	"net/http"
	"regexp"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
)

var entryPattern, proofPattern = regexp.MustCompile(`^[0-9a-f]{32}$`), regexp.MustCompile(`^[0-9a-f]{64}$`)

// Host e o que a sessao remota sabe e este pacote nao.
type Host interface {
	// Active: ha uma sessao de pe com este no.
	Active(ctx context.Context, id string) (bool, error)
	// Unlock confere a prova do PIN ou da senha deste no, com o bloqueio de sempre;
	// near diz se veio de perto (so ai o PIN serve). status e o codigo da recusa.
	Unlock(ctx context.Context, id, entry, proof string, near bool) (status int, err error)
}

// state e o que o painel mostra de um no.
type state struct {
	Enabled bool `json:"enabled"`
	Policy
	Locked       bool  `json:"locked"`
	AuthorizedAt int64 `json:"authorizedAt"`
}

func (g *Guard) state(ctx context.Context, id string) (state, error) {
	on, err := enabled(ctx, g.db)
	if err != nil {
		return state{}, err
	}
	policy, err := load(ctx, g.db, id)
	since, _ := g.ledger.at(id)
	return state{on, policy, on && !g.Open(ctx, id), since}, err
}

// RegisterRoutes liga o painel (escolher, autorizar, bloquear) e o programa de
// computador, que entrega o PIN ou a senha que o agente recebeu.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, g *Guard, host Host, aud *audit.Client) {
	record := func(r *http.Request, event, id string) {
		user, _ := auth.SessionUser(r, admin)
		aud.Record(r.Context(), event, user, map[string]any{"section": "remote-control", "id": id})
	}
	answer := func(w http.ResponseWriter, r *http.Request, id string) {
		now, err := g.state(r.Context(), id)
		if err != nil {
			http.Error(w, "erro interno", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(now)
	}
	decode := func(w http.ResponseWriter, r *http.Request, target any) bool {
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(target) != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return false
		}
		return true
	}
	const path = "/api/remote-control/nodes/{id}/session"
	mux.HandleFunc("GET "+path, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		answer(w, r, r.PathValue("id"))
	}))
	mux.HandleFunc("PUT "+path, auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		id, policy := r.PathValue("id"), Policy{}
		if !decode(w, r, &policy) {
			return
		}
		if err := save(r.Context(), g.db, id, policy); err != nil {
			http.Error(w, "não foi possível guardar: "+errPolicy.Error(), http.StatusBadRequest)
			return
		}
		g.wake()
		record(r, "remote_control_session_policy", id)
		answer(w, r, id)
	}))
	mux.HandleFunc("POST "+path+"/{action}", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		switch r.PathValue("action") {
		case "authorize":
			if active, err := host.Active(r.Context(), id); err != nil || !active {
				http.Error(w, "não há uma sessão ativa com este nó", http.StatusConflict)
				return
			}
			g.Authorize(id)
			record(r, "remote_control_session_authorized", id)
		case "lock":
			g.Lock(id)
			record(r, "remote_control_session_locked", id)
		default:
			http.NotFound(w, r)
			return
		}
		answer(w, r, id)
	}))
	mux.HandleFunc("POST /api/remote-control/agent/unlock", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ID     string `json:"id"`
			Entry  string `json:"entry"`
			Proof  string `json:"proof"`
			Medium string `json:"medium"`
		}
		if !decode(w, r, &body) {
			return
		}
		if !entryPattern.MatchString(body.Entry) || !proofPattern.MatchString(body.Proof) {
			http.Error(w, "pedido inválido", http.StatusBadRequest)
			return
		}
		if status, err := host.Unlock(r.Context(), body.ID, body.Entry, body.Proof, near(body.Medium)); err != nil {
			record(r, "remote_control_session_unlock_refused", body.ID)
			http.Error(w, err.Error(), status)
			return
		}
		g.Authorize(body.ID)
		record(r, "remote_control_session_unlocked", body.ID)
		answer(w, r, body.ID)
	}))
}
