package auth

import (
	"net/http"

	"bindnet/backend/internal/auth/device"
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
		// Quem ja tinha sessao entrou so com a senha: fica de fora, menos quem ligou.
		TurnedOn: func(w http.ResponseWriter, r *http.Request) error {
			err := keepOnlyThis(w, r, admin, admin.known)
			if err == nil {
				aud.Record(r.Context(), "sessions_ended", admin.Username, map[string]any{"reason": "second_step"})
			}
			return err
		},
	})
	admin.step = step
}

// registerLogin liga a entrada: a senha primeiro, sempre; so depois se diz se
// falta o segundo passo e que meios ha.
func registerLogin(mux *http.ServeMux, admin *Administrator, known *device.Known, aud auditRecorder) {
	gate := &gate{known: known}
	mux.HandleFunc("POST /api/auth/login", func(w http.ResponseWriter, r *http.Request) {
		c, ok := gate.check(w, r, admin)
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
		known.Remember(w, r, admin.secret(), overTLS(r))
		aud.Record(r.Context(), "login", admin.Username, details)
		w.WriteHeader(http.StatusNoContent)
	})

	// Desafio para a passkey: tambem so depois da senha, para ninguem de fora
	// saber que chaves ha.
	mux.HandleFunc("POST /api/auth/login/passkey", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := gate.check(w, r, admin); !ok {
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
