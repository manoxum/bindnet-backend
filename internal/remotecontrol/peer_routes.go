package remotecontrol

import (
	"encoding/json"
	"io"
	"net/http"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/remotecontrol/stun"
)

// phoneView e o acordo visto pelo celular, que nao recebe ligacoes: pergunta.
type phoneView struct {
	State   string `json:"state"`
	GrantID string `json:"grantId"`
	Terms
	ExpiresAt int64 `json:"expiresAt"` // segundos; 0 = sem prazo
	// Media: por que meios este computador aceita cada sessao.
	Media media.Rules `json:"media"`
	// STUN: o servidor que o app usa na internet direta ("" = desligado).
	STUN string `json:"stun"`
	// Proof: quem pediu escreveu a senha do celular; ele confere-a e aceita sozinho.
	Proof string `json:"passwordProof,omitempty"`
	// Near: aberto com um PIN, so vale perto.
	Near bool `json:"near,omitempty"`
}

func registerPeer(mux *http.ServeMux, s *Service, pairings *pairing.Service) {
	mux.HandleFunc("POST /api/mesh/pairing/{id}/"+s.kind.peer, func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 4<<10))
		if err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		p, err := pairings.SignedLive(r, r.PathValue("id"), body)
		if err != nil {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		w = pairing.Refusing(w, r, p) // a resposta e a mesma por qualquer caminho
		var m message
		if json.Unmarshal(body, &m) != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		m.near = m.Proof != "" && arrivedNear(r.Context(), r, p, pairings)
		given, err := s.receive(r.Context(), p, m)
		if err != nil {
			http.Error(w, err.Error(), statusOf(err))
			return
		}
		if given.Accepted {
			pairing.WriteSigned(w, r, p, given)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/mesh/pairing/{id}/"+s.kind.peer, func(w http.ResponseWriter, r *http.Request) {
		p, err := pairings.SignedMobile(r, r.PathValue("id"), nil)
		if err != nil {
			http.Error(w, "pedido não autorizado", http.StatusUnauthorized)
			return
		}
		e, err := s.find(r.Context(), p.ID)
		if err != nil {
			http.Error(w, err.Error(), statusOf(err))
			return
		}
		view := phoneViewOf(e)
		if view.STUN, err = stun.Load(r.Context(), s.db); err != nil {
			http.Error(w, "erro interno", http.StatusInternalServerError)
			return
		}
		if view.State == StatePendingIn {
			view.Proof = s.offered(p.ID, view.GrantID).proof
		}
		pairing.WriteSigned(w, r, p, view)
	})
}
