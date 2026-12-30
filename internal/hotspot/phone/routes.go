// Package phone deixa um celular emparelhado, com permissao propria dada no painel, ver e
// gerir o hotspot deste computador. So pela ligacao direta: o gateway abre o TLS a meio e veria
// a senha da rede, alem de poder repetir um pedido dentro da janela de tempo da assinatura.
package phone

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/workerapi"
)

// Pairings e o que se precisa de saber dos emparelhamentos.
type Pairings interface {
	SignedMobile(r *http.Request, id string, body []byte) (pairing.Pairing, error)
	MobileLive(ctx context.Context, id string) (pairing.Pairing, bool)
}

type service struct {
	pairings Pairings
	machine  machine
	record   func(ctx context.Context, event, actor string, details map[string]any)
}

// RegisterRoutes liga a API do celular (assinada) e a do painel (sessao).
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator, pairings Pairings, db *sql.DB, worker *workerapi.Client, trail *audit.Client) {
	s := &service{pairings: pairings, machine: local{db: db, worker: worker}, record: trail.Record}
	s.registerPhone(mux)
	s.registerPanel(mux, admin, db)
}

const base = "/api/mesh/pairing/{id}/hotspot"

func (s *service) registerPhone(mux *http.ServeMux) {
	mux.HandleFunc("GET "+base, s.signed(s.show))
	mux.HandleFunc("POST "+base+"/password", s.signed(s.password))
	mux.HandleFunc("POST "+base+"/start", s.signed(s.start))
	mux.HandleFunc("POST "+base+"/stop", s.signed(s.stop))
	mux.HandleFunc("PUT "+base+"/network", s.signed(s.network))
}

type call struct {
	w     http.ResponseWriter
	r     *http.Request
	phone pairing.Pairing
	body  []byte
}

func (c call) answer(value any) { pairing.WriteSigned(c.w, c.r, c.phone, value) }

// actor e o nome com que a acao fica na auditoria.
func (c call) actor() string { return "celular " + c.phone.PeerName }

// signed confere a assinatura, o caminho e a permissao. So o GET responde a quem a nao tem.
func (s *service) signed(next func(call)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
		if err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		phone, err := s.pairings.SignedMobile(r, r.PathValue("id"), body)
		if errors.Is(err, pairing.ErrMeshOff) {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		if err != nil {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		if pairing.RequestSource(r) == "" {
			http.Error(w, "o hotspot só se gere pela ligação direta ao computador, não pelo gateway", http.StatusForbidden)
			return
		}
		c := call{w: w, r: r, phone: phone, body: body}
		allowed, err := s.machine.Allowed(r.Context(), phone.ID)
		switch {
		case err != nil:
			http.Error(w, "falha ao ler a permissão", http.StatusInternalServerError)
		case allowed:
			next(c)
		case r.Method == http.MethodGet:
			c.answer(view{})
		default:
			http.Error(w, "Ative a gestão do hotspot para este celular no painel web do computador.", http.StatusForbidden)
		}
	}
}
