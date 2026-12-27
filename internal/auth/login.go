package auth

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"bindnet/backend/internal/auth/limits"
	"bindnet/backend/internal/auth/secondstep"
)

// maxLoginBody: a resposta de uma passkey e maior do que uma senha.
const maxLoginBody = 32 << 10

type credentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	secondstep.Answer
}

// UseSecondStep liga o segundo passo a entrada e as definicoes. Sem ele (testes)
// a entrada fica so com a senha.
func UseSecondStep(mux *http.ServeMux, admin *Administrator, step *secondstep.Service, aud auditRecorder, notify func(title, message string)) {
	step.Register(mux, secondstep.Host{
		Session: func(r *http.Request) (secondstep.Who, bool) {
			s, ok := current(r, admin)
			// Os tokens antigos sao iguais em todas as sessoes: nao distinguem quem
			// comecou o que. Cada visita ao painel troca-os.
			return secondstep.Who{Owner: "session:" + s.ID, User: s.Username}, ok && s.ID != ""
		},
		Password: admin.validPassword, Audit: aud, Notify: notify,
	})
	admin.step = step
}

// registerLogin liga a entrada: a senha primeiro, sempre; so depois se diz se
// falta o segundo passo e que meios ha.
func registerLogin(mux *http.ServeMux, admin *Administrator, aud auditRecorder) {
	limiter := &limits.Window{}
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		c, ok := checkPassword(w, r, admin, limiter)
		if !ok {
			return
		}
		var details map[string]any
		if admin.step != nil {
			method, err := admin.step.Check(r.Context(), secondstep.Entering(admin.Username), c.Answer)
			if err != nil {
				secondstep.Refuse(w, err)
				return
			}
			if method != "" {
				details = map[string]any{"secondStep": method}
			}
		}
		opened, err := newSession(admin.Username)
		if err == nil {
			err = renew(w, r, admin, opened)
		}
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		aud.Record(r.Context(), "login", admin.Username, details)
		w.WriteHeader(http.StatusNoContent)
	})

	// Desafio para a passkey: tambem so depois da senha, para ninguem de fora
	// saber que chaves ha.
	mux.HandleFunc("POST /api/auth/login/passkey", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := checkPassword(w, r, admin, limiter); !ok {
			return
		}
		if admin.step == nil {
			http.NotFound(w, r)
			return
		}
		offer, err := admin.step.Ask(r.Context(), secondstep.Entering(admin.Username))
		if err != nil {
			secondstep.Refuse(w, err)
			return
		}
		secondstep.Reply(w, offer)
	})
}

func checkPassword(w http.ResponseWriter, r *http.Request, admin *Administrator, limiter *limits.Window) (credentials, bool) {
	var c credentials
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLoginBody)).Decode(&c); err != nil {
		http.Error(w, "corpo invalido", http.StatusBadRequest)
		return c, false
	}
	if wait, ok := limiter.Reserve(time.Now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		http.Error(w, "muitas tentativas de login; aguarde um minuto e tente de novo", http.StatusTooManyRequests)
		return c, false
	}
	if c.Username != admin.Username || !admin.validPassword(c.Password) {
		http.Error(w, "usuario ou senha invalidos", http.StatusUnauthorized)
		return c, false
	}
	limiter.Reset()
	return c, true
}
