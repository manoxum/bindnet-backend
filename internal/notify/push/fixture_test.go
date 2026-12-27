package push

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/notify/push/pushtest"
	"bindnet/backend/internal/notify/push/webpush"
)

type silentAudit struct{}

func (silentAudit) Record(context.Context, string, string, map[string]any) {}

type fixture struct {
	t       *testing.T
	db      *sql.DB
	admin   *auth.Administrator
	service *Service
	browser *pushtest.Service
	mux     *http.ServeMux
}

func setup(t *testing.T) *fixture {
	t.Helper()
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("sem BINDNET_TEST_DATABASE_URL_A")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec(`TRUNCATE push_subscriptions, push_config, panel_notifications`); err != nil {
		t.Fatal(err)
	}
	key, err := loadKey(t.Context(), db)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, db: db, admin: &auth.Administrator{Username: "admin", SecretHex: "abcdef"}, browser: pushtest.New(t), mux: http.NewServeMux()}
	f.service = newService(db, f.admin, webpush.NewTestClient(key, "https://admin.bindnet.local.com", f.browser.Client()))
	f.service.retries = []time.Duration{time.Millisecond, time.Millisecond}
	RegisterRoutes(f.mux, f.admin, f.service, silentAudit{})
	auth.RegisterRoutes(f.mux, f.admin, silentAudit{})
	return f
}

// call faz um pedido com a sessao dada (assinada como o painel a assina).
func (f *fixture) call(session, method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if session != "" {
		payload, _ := json.Marshal(map[string]any{"username": "admin", "id": session, "exp": time.Now().Add(time.Hour).Unix()})
		encoded := base64.RawURLEncoding.EncodeToString(payload)
		secret, _ := hex.DecodeString(f.admin.SecretHex)
		mac := hmac.New(sha256.New, secret)
		mac.Write([]byte(encoded))
		r.AddCookie(&http.Cookie{Name: "bindnet_session", Value: encoded + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))})
	}
	w := httptest.NewRecorder()
	f.mux.ServeHTTP(w, r)
	return w
}

func (f *fixture) subscription(endpoint, kinds string) string {
	encode := base64.RawURLEncoding.EncodeToString
	return `{"endpoint":"` + endpoint + `","keys":{"p256dh":"` + encode(f.browser.Browser.PublicKey().Bytes()) + `","auth":"` + encode(f.browser.Auth) + `"}` + kinds + `}`
}

// subscribe inscreve pela rota e aponta depois o endereco ao servico de
// imitacao, que a rota (bem) recusaria por ser 127.0.0.1.
func (f *fixture) subscribe(session, kinds string) {
	f.t.Helper()
	if w := f.call(session, "PUT", "/api/push/subscription", f.subscription("https://push.example.com/"+session, `,"kinds":[`+kinds+`]`)); w.Code != http.StatusNoContent {
		f.t.Fatalf("inscrever %s: %d %s", session, w.Code, w.Body)
	}
	if _, err := f.db.Exec(`UPDATE push_subscriptions SET endpoint = $1 WHERE endpoint = $2`, f.browser.URL+"/"+session, "https://push.example.com/"+session); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) count() (n int) {
	f.t.Helper()
	if err := f.db.QueryRow(`SELECT count(*) FROM push_subscriptions`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}
