// Package phoneswitch deixa um celular emparelhado, com permissao propria dada no painel,
// ligar e desligar o «Encontrar pelo ID pela internet» deste computador. So pela ligacao
// direta: publica o IP do computador, e o gateway abre o TLS a meio.
package phoneswitch

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing"
)

// Pairings e o que se precisa de saber dos emparelhamentos.
type Pairings interface {
	SignedMobile(r *http.Request, id string, body []byte) (pairing.Pairing, error)
	MobileLive(ctx context.Context, id string) (pairing.Pairing, bool)
}

type service struct {
	pairings Pairings
	store    store
	record   func(ctx context.Context, event, actor string, details map[string]any)
}

// RegisterRoutes liga a API do celular (assinada) e a do painel (sessao).
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, pairings Pairings, db *sql.DB, trail *audit.Client) {
	s := &service{pairings: pairings, store: database{db}, record: trail.Record}
	s.registerPhone(mux)
	s.registerPanel(mux, admin)
}

const path = "/api/mesh/pairing/{id}/find-by-id"

type view struct {
	Allowed bool `json:"allowed"`
	Enabled bool `json:"enabled,omitempty"`
}

func (s *service) registerPhone(mux *http.ServeMux) {
	mux.HandleFunc("GET "+path, s.signed)
	mux.HandleFunc("PUT "+path, s.signed)
}

// signed confere a assinatura, o caminho e a permissao. So o GET responde a quem a nao tem.
func (s *service) signed(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<10))
	if err != nil {
		http.Error(w, "corpo inválido", http.StatusBadRequest)
		return
	}
	phone, err := s.pairings.SignedMobile(r, r.PathValue("id"), body)
	switch {
	case errors.Is(err, pairing.ErrMeshOff):
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	case err != nil:
		http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
		return
	case pairing.RequestSource(r) == "":
		http.Error(w, "isto só se muda pela ligação direta ao computador, não pelo gateway", http.StatusForbidden)
		return
	}
	allowed, err := s.store.Allowed(r.Context(), phone.ID)
	switch {
	case err != nil:
		http.Error(w, "falha ao ler a permissão", http.StatusInternalServerError)
		return
	case !allowed && r.Method == http.MethodGet:
		pairing.WriteSigned(w, r, phone, view{})
		return
	case !allowed:
		http.Error(w, "Dê a este celular a permissão no painel web do computador.", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodPut {
		var input struct {
			Enabled *bool `json:"enabled"`
		}
		if json.Unmarshal(body, &input) != nil || input.Enabled == nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		if err := s.store.SetEnabled(r.Context(), *input.Enabled); err != nil {
			http.Error(w, "falha ao guardar", http.StatusInternalServerError)
			return
		}
		s.record(context.WithoutCancel(r.Context()), "mobile_find_by_id_changed", "celular "+phone.PeerName,
			map[string]any{"section": "mesh-pairing", "id": phone.ID, "enabled": *input.Enabled})
	}
	pairing.WriteSigned(w, r, phone, view{Allowed: true, Enabled: s.store.Enabled(r.Context())})
}
