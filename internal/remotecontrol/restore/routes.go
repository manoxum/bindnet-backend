package restore

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing"
)

const maxBody = 4 << 10

// RegisterPeer e a rota do computador visitado: so responde a um pedido assinado pelo
// emparelhamento. Um Bindnet antigo nao a tem, e entao nada se repoe.
func RegisterPeer(mux *http.ServeMux, host Host, own *PublicIP) {
	mux.HandleFunc("POST /api/mesh/pairing/{id}/restore", func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		p, err := host.Signed(r, r.PathValue("id"), body)
		if err != nil {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		w = pairing.Refusing(w, r, p)
		var ask request
		if json.Unmarshal(body, &ask) != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		pin := host.Near(r, p)
		observed := ""
		if !pin && !host.Tunnelled(r) {
			observed = Observed(pairing.RequestSource(r))
			pin = SamePublic(observed, "", own.Address(r.Context()))
		}
		// O IP que o outro declara so abre com a senha: um no comprometido pode mentir, e um
		// PIN curto caia por tentativas.
		near := pin || observed == "" && SamePublic("", ask.PublicAddress, own.Address(r.Context()))
		got, err := answer(r.Context(), host, p, near, pin, ask)
		if err != nil {
			status := http.StatusInternalServerError
			var said interface{ HTTPStatus() int }
			if errors.As(err, &said) {
				status = said.HTTPStatus()
			}
			http.Error(w, err.Error(), status)
			return
		}
		switch {
		case got.State == stateApproved:
			host.Restored(r.Context(), p)
		case ask.Restored && (got.State == stateReady || got.State == stateNoSecret):
			host.Reopened(r.Context(), p)
		}
		pairing.WriteSigned(w, r, p, got)
	})
}

// RegisterRoutes e o que o painel deste computador usa: o interruptor, os pedidos de PIN, a
// resposta e o cancelar. O segredo nunca vai para a auditoria nem para os registos.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB, v *Visitor, aud *audit.Client) {
	note := func(r *http.Request, event string, details map[string]any) {
		user, _ := auth.SessionUser(r, admin)
		details["section"] = "remote-control"
		aud.Record(r.Context(), event, user, details)
	}
	send := func(w http.ResponseWriter, value any) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(value)
	}
	read := func(w http.ResponseWriter, r *http.Request, target any) bool {
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(target) != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return false
		}
		return true
	}
	mux.HandleFunc("PUT /api/remote-control/restore/{id}", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			On bool `json:"on"`
		}
		if !read(w, r, &body) {
			return
		}
		if err := Set(r.Context(), db, r.PathValue("id"), body.On); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		v.wake()
		note(r, "remote_control_restore", map[string]any{"id": r.PathValue("id"), "on": body.On})
		send(w, body)
	}))
	mux.HandleFunc("GET /api/remote-control/restore", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		send(w, map[string]any{"prompts": v.Prompts()})
	}))
	mux.HandleFunc("POST /api/remote-control/restore/{id}", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Secret string `json:"secret"`
		}
		if !read(w, r, &body) {
			return
		}
		id := r.PathValue("id")
		err := v.Approve(r.Context(), id, body.Secret)
		note(r, "remote_control_restore_unlock", map[string]any{"id": id, "ok": err == nil})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		send(w, map[string]any{"ok": true})
	}))
	mux.HandleFunc("DELETE /api/remote-control/restore/{id}", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		v.Dismiss(r.PathValue("id"))
		send(w, map[string]any{"ok": true})
	}))
}
