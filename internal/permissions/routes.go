package permissions

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing"
)

// Pairings e o que se precisa de saber dos emparelhamentos.
type Pairings interface {
	List(ctx context.Context) ([]pairing.Public, error)
	SignedMobile(r *http.Request, id string, body []byte) (pairing.Pairing, error)
}

type service struct {
	db       *sql.DB
	pairings Pairings
	changed  func()
}

// View e a arvore de um no. Editable: quem a le tambem a pode mudar.
type View struct {
	Mobile   bool   `json:"mobile"`
	Editable bool   `json:"editable"`
	Items    []Item `json:"items"`
}

// RegisterRoutes liga a API do painel e dos programas (sessao) e a do celular (assinada, so de leitura):
// quem da a permissao e sempre o dono, neste computador. changed corre depois de cada mudanca.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, pairings Pairings, db *sql.DB, trail *audit.Client, changed func()) {
	s := &service{db: db, pairings: pairings, changed: changed}
	mux.HandleFunc("GET /api/mesh/pairings/{id}/permissions", auth.RequireSession(admin, s.show))
	mux.HandleFunc("PUT /api/mesh/pairings/{id}/permissions", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		if changes, ok := s.change(w, r); ok {
			user, _ := auth.SessionUser(r, admin)
			trail.Record(context.WithoutCancel(r.Context()), "mesh_permissions_changed", user, map[string]any{"section": "mesh-pairing", "id": r.PathValue("id"), "values": changes})
		}
	}))
	mux.HandleFunc("GET /api/mesh/pairing/{id}/permissions", s.signed)
}

func (s *service) view(ctx context.Context, id string, mobile, editable bool) (View, error) {
	chosen, err := Load(ctx, s.db, id)
	return View{Mobile: mobile, Editable: editable, Items: Tree(mobile, chosen)}, err
}

// find diz se o no existe e se e um celular.
func (s *service) find(ctx context.Context, id string) (mobile bool, err error) {
	list, err := s.pairings.List(ctx)
	if err != nil {
		return false, err
	}
	for _, one := range list {
		if one.ID == id {
			return one.Mobile, nil
		}
	}
	return false, pairing.ErrNotFound
}

func refuse(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	if errors.Is(err, pairing.ErrNotFound) {
		status = http.StatusNotFound
	}
	http.Error(w, err.Error(), status)
}

func (s *service) show(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	mobile, err := s.find(r.Context(), id)
	if err != nil {
		refuse(w, err)
		return
	}
	view, err := s.view(r.Context(), id, mobile, true)
	if err != nil {
		refuse(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(view)
}

func (s *service) change(w http.ResponseWriter, r *http.Request) (Choices, bool) {
	var input struct {
		Values Choices `json:"values"`
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&input) != nil || len(input.Values) == 0 {
		http.Error(w, "corpo inválido", http.StatusBadRequest)
		return nil, false
	}
	id := r.PathValue("id")
	mobile, err := s.find(r.Context(), id)
	if err == nil {
		err = Save(r.Context(), s.db, id, mobile, input.Values)
	}
	if err != nil {
		refuse(w, err)
		return nil, false
	}
	s.changed()
	s.show(w, r)
	return input.Values, true
}

func (s *service) signed(w http.ResponseWriter, r *http.Request) {
	phone, err := s.pairings.SignedMobile(r, r.PathValue("id"), nil)
	if err != nil {
		http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
		return
	}
	view, err := s.view(r.Context(), phone.ID, true, false)
	if err != nil {
		http.Error(w, "falha ao ler as permissões", http.StatusInternalServerError)
		return
	}
	pairing.WriteSigned(w, r, phone, view)
}
