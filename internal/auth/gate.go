package auth

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"bindnet/backend/internal/auth/device"
	"bindnet/backend/internal/auth/limits"
)

// gate confere a senha e conta as tentativas. Um browser que ja entrou aqui tem
// conta propria: a global pode estar gasta por outros.
type gate struct {
	everyone limits.Window
	known    *device.Known
}

func (g *gate) check(w http.ResponseWriter, r *http.Request, admin *Administrator) (credentials, bool) {
	var c credentials
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxLoginBody)).Decode(&c); err != nil {
		http.Error(w, "corpo invalido", http.StatusBadRequest)
		return c, false
	}
	wait, ok, familiar := g.known.Reserve(r, admin.secret(), time.Now())
	if !familiar {
		wait, ok = g.everyone.Reserve(time.Now())
	}
	if !ok {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		http.Error(w, "muitas tentativas de login; aguarde um minuto e tente de novo", http.StatusTooManyRequests)
		return c, false
	}
	if c.Username != admin.Username || !admin.validPassword(c.Password) {
		http.Error(w, "usuario ou senha invalidos", http.StatusUnauthorized)
		return c, false
	}
	if !familiar {
		g.everyone.Reset()
	}
	return c, true
}
