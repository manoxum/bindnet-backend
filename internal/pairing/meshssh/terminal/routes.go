package terminal

import (
	"encoding/json"
	"net/http"
	"time"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/auth/secondstep"
	"bindnet/backend/internal/pairing/meshssh/hostkeys"
	"bindnet/backend/internal/pairing/meshssh/records"
	"bindnet/backend/internal/pairing/meshssh/terminal/entry"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/respond"
	"bindnet/backend/internal/pairing/store"
	"bindnet/backend/internal/platform/requestip"
)

// Register regista as rotas do terminal. Todas pedem a sessao do painel.
func Register(mux *http.ServeMux, admin *auth.Administrator, s *Service) {
	mux.HandleFunc("GET /api/mesh/terminal", auth.RequireSession(admin, s.nodes))
	mux.HandleFunc("GET /api/mesh/terminal/ws", auth.RequireSession(admin, s.open))
	mux.HandleFunc("POST /api/mesh/terminal/tickets", auth.RequireSession(admin, s.issueTicket))
	mux.HandleFunc("POST /api/mesh/ssh/host-keys/forget", auth.RequireSession(admin, s.forgetKey))
}

type nodeView struct {
	PairingID string `json:"pairingId"`
	PeerName  string `json:"peerName"`
}

// nodes lista os nos a que se pode pedir um terminal.
func (s *Service) nodes(w http.ResponseWriter, r *http.Request) {
	pairings, err := store.List(r.Context(), s.DB)
	if err != nil {
		http.Error(w, "erro interno", http.StatusInternalServerError)
		return
	}
	views := []nodeView{}
	for _, p := range pairings {
		if p.Live(time.Now()) && !p.Mobile {
			views = append(views, nodeView{PairingID: p.ID, PeerName: p.PeerName})
		}
	}
	respond.JSON(w, http.StatusOK, map[string]any{"enabled": s.CanReceive(r.Context()), "nodes": views, "maxOpen": entry.MaxOpen})
}

type proof struct {
	PairingID string `json:"pairingId"`
	Side      string `json:"side"`
	secondstep.Proof
}

// maxProof: a resposta de uma chave de acesso e maior do que uma senha.
const maxProof = 32 << 10

// prove le o pedido e confirma a senha do painel e o segundo passo, se estiver
// ligado; responde se falhar.
func (s *Service) prove(w http.ResponseWriter, r *http.Request) (proof, model.Pairing, bool) {
	var input proof
	if err := entry.FromPanel(r); err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return input, model.Pairing{}, false
	}
	if json.NewDecoder(http.MaxBytesReader(w, r.Body, maxProof)).Decode(&input) != nil {
		http.Error(w, "corpo inválido", http.StatusBadRequest)
		return input, model.Pairing{}, false
	}
	if err := s.admin.Confirm(r, input.Proof); err != nil {
		user, _ := auth.SessionUser(r, s.admin)
		s.record(user, "mesh_terminal_identity_refused", map[string]any{"id": input.PairingID, "address": requestip.ClientIP(r)})
		secondstep.Refuse(w, err)
		return input, model.Pairing{}, false
	}
	p, err := store.Get(r.Context(), s.DB, input.PairingID)
	if err != nil || !p.Live(time.Now()) || p.Mobile {
		http.Error(w, "emparelhamento ativo desconhecido", http.StatusNotFound)
		return input, model.Pairing{}, false
	}
	return input, p, true
}

func (s *Service) issueTicket(w http.ResponseWriter, r *http.Request) {
	_, p, ok := s.prove(w, r)
	if !ok {
		return
	}
	value, err := s.tickets.Issue(auth.SessionID(r, s.admin), p.ID, time.Now())
	if err != nil {
		http.Error(w, err.Error(), http.StatusTooManyRequests)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	respond.JSON(w, http.StatusOK, map[string]string{"ticket": value})
}

// forgetKey esquece uma chave de anfitriao que mudou por uma razao conhecida.
func (s *Service) forgetKey(w http.ResponseWriter, r *http.Request) {
	input, p, ok := s.prove(w, r)
	if !ok {
		return
	}
	place := hostkeys.Place{PairingID: p.ID, Side: hostkeys.SidePeer}
	if input.Side == hostkeys.SideHost {
		served, err := records.GetPeer(r.Context(), s.DB, p.ID)
		if err != nil {
			http.Error(w, "erro interno", http.StatusInternalServerError)
			return
		}
		place.Side, place.Target = hostkeys.SideHost, served.Target
	}
	if err := hostkeys.Forget(r.Context(), s.DB, place); err != nil {
		http.Error(w, "erro interno", http.StatusInternalServerError)
		return
	}
	user, _ := auth.SessionUser(r, s.admin)
	s.record(user, "mesh_ssh_host_key_forgotten", map[string]any{"id": p.ID, "peer": p.PeerName, "side": place.Side, "address": requestip.ClientIP(r)})
	w.WriteHeader(http.StatusNoContent)
}
