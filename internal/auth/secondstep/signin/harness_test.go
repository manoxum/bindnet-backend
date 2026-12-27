// Package signin_test entra no painel como as pessoas entram: pela rota de login,
// com a base descartavel de BINDNET_TEST_DATABASE_URL_A e as migracoes aplicadas.
package signin_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/auth/secondstep"
	"bindnet/backend/internal/auth/secondstep/totp"
)

const (
	origin   = "https://admin.bindnet.local.com"
	password = "senha-de-teste"
)

type body = map[string]any

type panel struct {
	*testing.T
	mux     *http.ServeMux
	db      *sql.DB
	step    *secondstep.Service
	keyPath string
	events  []string
	notices []string
}

func (p *panel) Record(_ context.Context, event, _ string, _ map[string]any) {
	p.events = append(p.events, event)
}

func open(t *testing.T) *panel {
	t.Helper()
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	p := &panel{T: t, mux: http.NewServeMux(), db: db, keyPath: filepath.Join(t.TempDir(), "second-step.key")}
	p.step = secondstep.New(db, p.keyPath)
	if err := p.step.Reset(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.step.Reset(context.Background()); db.Close() })
	hash := []byte("sal")
	for range 200_000 {
		mac := hmac.New(sha256.New, []byte(password))
		mac.Write(hash)
		hash = mac.Sum(nil)
	}
	admin := &auth.Administrator{Username: "admin", SaltHex: hex.EncodeToString([]byte("sal")), HashHex: hex.EncodeToString(hash), SecretHex: "00ff"}
	auth.RegisterRoutes(p.mux, admin, p)
	auth.UseSecondStep(p.mux, admin, p.step, p, func(title, _ string) { p.notices = append(p.notices, title) })
	return p
}

// post envia JSON; into pode ser nil.
func (p *panel) post(path string, session *http.Cookie, send body, into any) *httptest.ResponseRecorder {
	p.Helper()
	data, _ := json.Marshal(send)
	request, answer := httptest.NewRequest(http.MethodPost, "/api/auth/"+path, bytes.NewReader(data)), httptest.NewRecorder()
	if session != nil {
		request.AddCookie(session)
	}
	p.mux.ServeHTTP(answer, request)
	if into != nil && json.Unmarshal(answer.Body.Bytes(), into) != nil {
		p.Fatalf("%s: %d %s", path, answer.Code, answer.Body)
	}
	return answer
}

// login junta a resposta do segundo passo a senha certa.
func (p *panel) login(extra body) *httptest.ResponseRecorder {
	p.Helper()
	return p.post("login", nil, with(extra), nil)
}

func with(extra body) body {
	full := body{"username": "admin", "password": password}
	for key, value := range extra {
		full[key] = value
	}
	return full
}

func (p *panel) enter(extra body) *http.Cookie {
	p.Helper()
	answer := p.login(extra)
	for _, cookie := range answer.Result().Cookies() {
		if answer.Code == http.StatusNoContent && strings.HasSuffix(cookie.Name, "bindnet_session") {
			return cookie
		}
	}
	p.Fatalf("nao entrou: %d %s", answer.Code, answer.Body)
	return nil
}

func (p *panel) refuses(what string, answer *httptest.ResponseRecorder, status int) {
	p.Helper()
	if answer.Code != status || len(answer.Result().Cookies()) != 0 {
		p.Fatalf("%s: %d %s (cookies: %d), esperado %d", what, answer.Code, answer.Body, len(answer.Result().Cookies()), status)
	}
}

// enableCode liga o codigo temporario e devolve o segredo e os codigos de recuperacao.
func (p *panel) enableCode(session *http.Cookie, proof body) ([]byte, []string) {
	p.Helper()
	var setup struct{ ID, Secret, URI string }
	p.post("second-step/code", session, with(proof), &setup)
	secret, err := base32.StdEncoding.DecodeString(setup.Secret)
	if err != nil || setup.ID == "" {
		p.Fatal("sem segredo", err)
	}
	var done struct{ RecoveryCodes []string }
	p.post("second-step/code/confirm", session, body{"id": setup.ID, "code": code(secret, 0)}, &done)
	return secret, done.RecoveryCodes
}

func code(secret []byte, offset int64) string {
	return totp.Code(secret, time.Now().Unix()/totp.Period+offset)
}

// later faz de conta que o ultimo codigo foi usado ha muito tempo.
func (p *panel) later() {
	p.Helper()
	if _, err := p.db.Exec(`UPDATE admin_second_step_totp SET last_step = 0`); err != nil {
		p.Fatal(err)
	}
}

func (p *panel) recorded(event string) bool { return slices.Contains(p.events, event) }
