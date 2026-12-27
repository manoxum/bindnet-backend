package secondstep

import (
	"context"
	"encoding/json"
	"net/http"
)

const maxBody = 64 << 10

// request junta o que as rotas das definicoes recebem; cada uma usa a sua parte.
type request struct {
	Proof
	ID       string          `json:"id"`
	Name     string          `json:"name"`
	What     string          `json:"what"`
	Response json.RawMessage `json:"response"`
}

type codes struct {
	RecoveryCodes []string `json:"recoveryCodes"`
}

// Register liga as rotas das definicoes. Todas exigem sessao; as que mudam
// alguma coisa exigem tambem a prova (senha e segundo passo), e as de confirmar
// so aceitam o que a mesma sessao comecou com essa prova.
func (s *Service) Register(mux *http.ServeMux, host Host) {
	s.host = host
	const base = "/api/auth/second-step"
	mux.HandleFunc("GET "+base, s.session(func(ctx context.Context, _ Who, _ request) (any, error) {
		return s.view(ctx)
	}))
	mux.HandleFunc("POST "+base+"/challenge", s.session(func(ctx context.Context, who Who, _ request) (any, error) {
		return s.Ask(ctx, who)
	}))
	mux.HandleFunc("POST "+base+"/code", s.proved(func(_ context.Context, who Who, _ request) (any, error) {
		return s.startCode(who)
	}))
	mux.HandleFunc("POST "+base+"/code/confirm", s.session(func(ctx context.Context, who Who, r request) (any, error) {
		shown, err := s.confirmCode(ctx, who, r.ID, r.Code)
		return codes{shown}, err
	}))
	mux.HandleFunc("POST "+base+"/passkey", s.proved(func(ctx context.Context, who Who, r request) (any, error) {
		return s.startPasskey(ctx, who, r.Name)
	}))
	mux.HandleFunc("POST "+base+"/passkey/confirm", s.session(func(ctx context.Context, who Who, r request) (any, error) {
		shown, err := s.confirmPasskey(ctx, who, r.ID, r.Response)
		return codes{shown}, err
	}))
	mux.HandleFunc("POST "+base+"/recovery", s.proved(func(ctx context.Context, who Who, _ request) (any, error) {
		shown, err := s.newRecovery(ctx, who)
		return codes{shown}, err
	}))
	mux.HandleFunc("POST "+base+"/remove", s.proved(func(ctx context.Context, who Who, r request) (any, error) {
		return codes{[]string{}}, s.remove(ctx, who, r.What, r.ID)
	}))
}

type action func(context.Context, Who, request) (any, error)

func (s *Service) proved(next action) http.HandlerFunc {
	return s.session(func(ctx context.Context, who Who, r request) (any, error) {
		if err := s.Prove(ctx, who, r.Proof); err != nil {
			return nil, err
		}
		return next(ctx, who, r)
	})
}

func (s *Service) session(next action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		who, ok := s.host.Session(r)
		if !ok {
			http.Error(w, "nao autenticado", http.StatusUnauthorized)
			return
		}
		var body request
		if r.Method != http.MethodGet && r.ContentLength != 0 {
			if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&body); err != nil {
				http.Error(w, "corpo invalido", http.StatusBadRequest)
				return
			}
		}
		first := false
		result, err := next(context.WithValue(r.Context(), turnedOn{}, &first), who, body)
		if err == nil && first && s.host.TurnedOn != nil {
			err = s.host.TurnedOn(w, r)
		}
		if err != nil {
			Refuse(w, err)
			return
		}
		Reply(w, result)
	}
}

// Reply nunca fica em cache: pode levar o segredo ou os codigos de recuperacao.
func Reply(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(value)
}
