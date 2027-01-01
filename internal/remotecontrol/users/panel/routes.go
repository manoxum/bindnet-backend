// Package panel e a API dos utilizadores remotos, so com sessao do painel. Nenhuma rota entre nos chega aqui: quem da e
// tira acesso e sempre o dono, neste computador.
package panel

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/permissions"
	"bindnet/backend/internal/remotecontrol/users"
	"bindnet/backend/internal/remotecontrol/users/agreement"
)

// Host muda os utilizadores com as sessoes paradas e encerra as que deixaram de ser permitidas.
type Host interface {
	SaveUser(ctx context.Context, id string, in users.Input) (users.User, error)
	DeleteUser(ctx context.Context, id string) error
	SaveStandard(ctx context.Context, changes agreement.Choices) error
}

// View e a pagina: os utilizadores e o acordo padrao, com o catalogo para o desenhar.
type View struct {
	Users    []users.User       `json:"users"`
	Standard []permissions.Item `json:"standard"`
}

type service struct {
	admin *auth.Administrator
	store *users.Store
	host  Host
	trail *audit.Client
	read  func(context.Context) (agreement.Choices, error)
}

// RegisterRoutes liga as rotas.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, store *users.Store, standard func(context.Context) (agreement.Choices, error), host Host, trail *audit.Client) {
	s := &service{admin: admin, store: store, host: host, trail: trail, read: standard}
	mux.HandleFunc("GET /api/remote-users", auth.RequireSession(admin, s.list))
	mux.HandleFunc("POST /api/remote-users", auth.RequireSession(admin, s.save))
	mux.HandleFunc("PUT /api/remote-users/standard", auth.RequireSession(admin, s.standard))
	mux.HandleFunc("PUT /api/remote-users/{id}", auth.RequireSession(admin, s.save))
	mux.HandleFunc("DELETE /api/remote-users/{id}", auth.RequireSession(admin, s.remove))
}

func (s *service) record(r *http.Request, event string, detail map[string]any) {
	user, _ := auth.SessionUser(r, s.admin)
	detail["section"] = "remote-users"
	s.trail.Record(context.WithoutCancel(r.Context()), event, user, detail)
}

func (s *service) list(w http.ResponseWriter, r *http.Request) {
	all, err := s.store.List(r.Context())
	if err != nil {
		refuse(w, err)
		return
	}
	standard, err := s.read(r.Context())
	reply(w, View{Users: all, Standard: agreement.Tree(standard)}, err)
}

func (s *service) save(w http.ResponseWriter, r *http.Request) {
	var in users.Input
	if !decode(w, r, &in) {
		return
	}
	saved, err := s.host.SaveUser(r.Context(), r.PathValue("id"), in)
	if err == nil {
		// Diz-se que o segredo mudou, nunca qual.
		s.record(r, "remote_user_saved", map[string]any{"user": saved.ID, "enabled": saved.Enabled, "agreement": saved.Agreement,
			"secret": in.Password != "" || in.PIN != "" || in.DropPassword || in.DropPIN})
	}
	reply(w, saved, err)
}

func (s *service) remove(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	err := s.host.DeleteUser(r.Context(), id)
	if err == nil {
		s.record(r, "remote_user_deleted", map[string]any{"user": id})
	}
	reply(w, map[string]bool{"ok": true}, err)
}

func (s *service) standard(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Values agreement.Choices `json:"values"`
	}
	if !decode(w, r, &in) {
		return
	}
	err := s.host.SaveStandard(r.Context(), in.Values)
	if err == nil {
		s.record(r, "remote_standard_agreement_changed", map[string]any{"values": in.Values})
	}
	reply(w, map[string]bool{"ok": true}, err)
}

func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(target) != nil {
		http.Error(w, "corpo inválido", http.StatusBadRequest)
		return false
	}
	return true
}

func refuse(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, users.ErrGone) || errors.Is(err, pairing.ErrNotFound) {
		status = http.StatusNotFound
	}
	http.Error(w, err.Error(), status)
}

func reply(w http.ResponseWriter, value any, err error) {
	if err != nil {
		refuse(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(value)
}
