package phonenotices

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing"
)

// Pairings é o que se precisa de saber dos emparelhamentos.
type Pairings interface {
	SignedMobile(r *http.Request, id string, body []byte) (pairing.Pairing, error)
	MobileLive(ctx context.Context, id string) (pairing.Pairing, bool)
}

// maxBody é o que o nginx deixa passar nesta API; o celular envia muito menos.
const maxBody = 64 << 10

// Register regista o envio do celular (protegido pela assinatura do emparelhamento) e as rotas
// do painel (com sessão). Devolve o que a lista de ficheiros diz a cada celular.
func Register(ctx context.Context, mux *http.ServeMux, admin *auth.Administrator, pairings Pairings) func(string) any {
	store := NewStore()
	mux.HandleFunc("PUT /api/mesh/pairing/{id}/notices", receive(pairings, store))
	mux.HandleFunc("GET /api/phone-notices", auth.RequireSession(admin, list(pairings, store)))
	mux.HandleFunc("POST /api/phone-notices/{phone}/orders", auth.RequireSession(admin, ask(pairings, store)))
	// Cada leitura do painel limpa antes de responder; a repetição apaga da memória o que é
	// de um celular desemparelhado com o painel fechado. Sem avisos guardados não consulta nada.
	go store.Run(ctx, pairings, 2*time.Second)
	return func(id string) any { return store.Hint(id) }
}

// receive é pública: só entra quem assina com a chave de um celular emparelhado e vivo. A
// resposta vai assinada, porque pode levar uma mensagem a enviar em nome da pessoa.
func receive(pairings Pairings, store *Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
		if err != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		phone, err := pairings.SignedMobile(r, r.PathValue("id"), body)
		if errors.Is(err, pairing.ErrMeshOff) {
			http.Error(w, err.Error(), http.StatusForbidden)
			return
		}
		if err != nil {
			http.Error(w, "assinatura inválida", http.StatusUnauthorized)
			return
		}
		var snapshot Snapshot
		if json.Unmarshal(body, &snapshot) != nil {
			http.Error(w, "corpo inválido", http.StatusBadRequest)
			return
		}
		// O gateway abre o TLS a meio do caminho: por ele só entra o «desligado», que apaga tudo.
		if snapshot.Rev != "" && pairing.RequestSource(r) == "" {
			http.Error(w, "os avisos não passam pelo gateway", http.StatusForbidden)
			return
		}
		orders := store.Put(phone.ID, phone.PeerName, snapshot)
		pairing.WriteSigned(w, r, phone, map[string]any{"orders": orders})
	}
}

func list(pairings Pairings, store *Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		store.Sweep(r.Context(), pairings)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"phones": store.Views()})
	}
}

func ask(pairings Pairings, store *Store) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var input Order
		if json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&input) != nil {
			http.Error(w, "pedido inválido", http.StatusBadRequest)
			return
		}
		id := r.PathValue("phone")
		if _, live := pairings.MobileLive(r.Context(), id); !live {
			store.Drop(id)
			http.Error(w, "esse celular já não está emparelhado", http.StatusNotFound)
			return
		}
		order, err := store.Ask(id, input.Notice, input.Action, input.Text)
		if err != nil {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]string{"id": order})
	}
}

// Sweep larga já o que é de celulares desemparelhados, e o que ficou velho.
func (s *Store) Sweep(ctx context.Context, pairings Pairings) {
	for _, id := range s.IDs() {
		if _, live := pairings.MobileLive(ctx, id); !live {
			s.Drop(id)
		}
	}
	s.Expire()
}

// Run repete a limpeza, para nada sobreviver ao emparelhamento com o painel fechado.
func (s *Store) Run(ctx context.Context, pairings Pairings, every time.Duration) {
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.Sweep(ctx, pairings)
		}
	}
}
