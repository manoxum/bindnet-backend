package linkrules

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/files/pages"
	"bindnet/backend/internal/files/pages/single"
	"bindnet/backend/internal/platform/requestip"
)

// Quanto tempo um browser que acertou na senha nao a volta a escrever.
const openFor = 12 * time.Hour

// Enter decide se o pedido pode seguir; se nao puder, responde e devolve false.
// Chama-se so com um link que existe: a pagina da senha nao diz o nome do que la
// esta. Na duvida (base sem resposta) nao abre.
func (s *Rules) Enter(w http.ResponseWriter, r *http.Request, token string) bool {
	rule, err := s.Of(r.Context(), token)
	if err != nil {
		log.Printf("[backend] ficheiros: regras do link: %v", err)
		http.Error(w, "de momento nao se consegue abrir este link", http.StatusServiceUnavailable)
		return false
	}
	asked := r.URL.Query().Get("status") != ""
	if rule.Expired() {
		switch {
		case asked:
			state(w, false)
		case pages.WantsHTML(r):
			single.ServeGone(w)
		default:
			http.NotFound(w, r)
		}
		return false
	}
	unlocking := r.Method == http.MethodPost && r.URL.Query().Get("unlock") != ""
	if !rule.Locked() || opened(r, token, rule) {
		if unlocking { // a senha foi retirada, ou outro separador ja a escreveu
			w.WriteHeader(http.StatusNoContent)
		}
		return !unlocking
	}
	switch {
	case unlocking:
		s.unlock(w, r, token, rule)
	case asked:
		state(w, true)
	case pages.WantsHTML(r):
		single.ServeLock(w)
	default:
		http.Error(w, "este link tem senha: abra-o num browser", http.StatusUnauthorized)
	}
	return false
}

func state(w http.ResponseWriter, found bool) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = fmt.Fprintf(w, `{"found":%t,"online":false,"rev":0,"locked":%t}`, found, found)
}

// unlock confere a senha escrita na pagina e deixa um cookie que so serve a este link.
func (s *Rules) unlock(w http.ResponseWriter, r *http.Request, token string, rule Rule) {
	w.Header().Set("Cache-Control", "no-store")
	from := requestip.ClientIP(r)
	if !s.tries.allowed(token, from, strings.HasPrefix(r.URL.Path, "/api/files/pub/")) {
		http.Error(w, "demasiadas tentativas; espere um minuto", http.StatusTooManyRequests)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1024)
	word := r.PostFormValue("password")
	select {
	case checking <- struct{}{}:
	case <-r.Context().Done():
		return
	}
	wrong := bcrypt.CompareHashAndPassword([]byte(rule.hash), []byte(word)) != nil
	<-checking
	if wrong {
		http.Error(w, "a senha nao esta certa", http.StatusForbidden)
		return
	}
	s.tries.forgive(token, from)
	until := time.Now().Add(openFor).Unix()
	// Sem Path: fica o do pedido, tal como o browser o ve, que muda atras do gateway.
	http.SetCookie(w, &http.Cookie{Name: cookieName(token), Value: fmt.Sprintf("%d.%s", until, seal(token, rule, until)),
		HttpOnly: true, Secure: auth.OverTLS(r), SameSite: http.SameSiteLaxMode, MaxAge: int(openFor.Seconds())})
	w.WriteHeader(http.StatusNoContent)
}

// seal parte da senha guardada: muda-la fecha logo a quem ja tinha entrado.
func seal(token string, rule Rule, until int64) string {
	mac := hmac.New(sha256.New, []byte(rule.hash))
	fmt.Fprintf(mac, "bindnet-link:%s:%d", token, until)
	return hex.EncodeToString(mac.Sum(nil))
}

func opened(r *http.Request, token string, rule Rule) bool {
	cookie, err := r.Cookie(cookieName(token))
	if err != nil {
		return false
	}
	written, mark, _ := strings.Cut(cookie.Value, ".")
	until, err := strconv.ParseInt(written, 10, 64)
	return err == nil && time.Now().Unix() < until && hmac.Equal([]byte(mark), []byte(seal(token, rule, until)))
}

func cookieName(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "bindnet_link_" + hex.EncodeToString(sum[:6])
}
