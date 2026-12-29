package firstrun

import (
	"context"
	"log"
	"net/http"
	"strings"
	"sync"
	"unicode"

	"bindnet/backend/internal/platform/domain"

	"bindnet/backend/internal/strength"
)

const maxForm = 4 << 10

// assistant guarda o estado do assistente; so um pedido o consegue concluir.
type assistant struct {
	mu      sync.Mutex
	port    string
	caPEM   string
	fixed   string // dominio ja gravado, que nao se muda
	blocked string
	// unsafe diz porque e que, neste momento, o assistente nao pode gravar.
	unsafe   func(ctx context.Context) string
	finished bool
	// create grava o dominio e o administrador.
	create func(r *http.Request, username, password, base string) error
	// completed avisa o arranque de que pode continuar.
	completed func()
}

// local e o assistente na porta publicada so em loopback.
func (a *assistant) local() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !localPeer(r.RemoteAddr) || !loopbackHost(r.Host):
			log.Printf("[backend] assistente: pedido recusado de %q para %q", r.RemoteAddr, r.Host)
			http.Error(w, "o assistente só responde a este computador", http.StatusForbidden)
		case r.URL.Path != "/":
			http.NotFound(w, r)
		case r.Method == http.MethodGet:
			render(w, http.StatusOK, a.form("/", "", a.fixed, ""))
		case r.Method != http.MethodPost:
			http.Error(w, "método não permitido", http.StatusMethodNotAllowed)
		case !sameComputer(r):
			http.Error(w, "pedido de outra página recusado", http.StatusForbidden)
		default:
			a.submit(w, r)
		}
	})
}

// public e a mesma pagina vista pela porta 80, atraves do nginx. Nao recebe
// dados: o formulario envia para a porta de loopback, que so este computador tem.
func (a *assistant) public(w http.ResponseWriter, r *http.Request) {
	if !loopbackHost(r.Host) {
		http.NotFound(w, r)
		return
	}
	render(w, http.StatusOK, a.form("http://127.0.0.1:"+a.port+"/", "", a.fixed, ""))
}

func (a *assistant) form(action, username, base, problem string) view {
	return view{Action: action, Username: username, Domain: base, FixedDomain: a.fixed != "", Error: problem, Blocked: a.blocked}
}

func (a *assistant) submit(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "pedido inválido", http.StatusBadRequest)
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.finished || a.blocked != "" {
		http.Error(w, "o assistente já não está disponível", http.StatusConflict)
		return
	}
	if a.unsafe != nil {
		if reason := a.unsafe(r.Context()); reason != "" {
			http.Error(w, reason, http.StatusConflict)
			return
		}
	}
	username, password := strings.TrimSpace(r.PostForm.Get("username")), r.PostForm.Get("password")
	raw := r.PostForm.Get("domain")
	if a.fixed != "" {
		raw = a.fixed
	}
	base, err := domain.Parse(raw)
	problem := credentialsProblem(username, password, r.PostForm.Get("confirm"))
	if problem == "" && err != nil {
		problem = err.Error()
	}
	if problem != "" {
		render(w, http.StatusUnprocessableEntity, a.form("/", username, raw, problem))
		return
	}
	if err := a.create(r, username, password, base); err != nil {
		render(w, http.StatusInternalServerError, a.form("/", username, base, "não foi possível gravar: "+err.Error()))
		return
	}
	a.finished = true
	render(w, http.StatusOK, view{Done: &done{Admin: "https://admin.bindnet." + base + "/", Portal: "http://bindnet." + base, CA: caLink(a.caPEM)}})
	a.completed()
}

func credentialsProblem(username, password, confirm string) string {
	switch {
	case username == "" || len(username) > 64 || strings.ContainsFunc(username, unicode.IsControl):
		return "indique um utilizador com até 64 caracteres"
	case strength.Password(password) != nil:
		return strength.Password(password).Error()
	case password != confirm:
		return "as duas senhas não são iguais"
	}
	return ""
}
