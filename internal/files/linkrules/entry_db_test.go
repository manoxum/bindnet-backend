package linkrules

import (
	"context"
	"database/sql"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Com BINDNET_TEST_DATABASE_URL numa base descartavel; usa a migracao a serio.
func rules(t *testing.T) *Rules {
	t.Helper()
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("sem BINDNET_TEST_DATABASE_URL")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	order, err := os.ReadFile("../../../../bindnet-migration/prisma/migrations/20270101220000_file_link_rules/migration.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(string(order)); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM file_link_rules`); err != nil {
		t.Fatal(err)
	}
	return New(db)
}

func ask(s *Rules, token, method, query, password string, cookies ...*http.Cookie) (*httptest.ResponseRecorder, bool) {
	r := httptest.NewRequest(method, "/api/files/r/"+token+"?"+query, strings.NewReader(url.Values{"password": {password}}.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("Accept", "text/html")
	for _, c := range cookies {
		r.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	return rec, s.Enter(rec, r, token)
}

func set(t *testing.T, s *Rules, token string, password *string, hours *int) {
	t.Helper()
	if err := s.Set(context.Background(), token, Change{Password: password, Hours: hours}); err != nil {
		t.Fatal(err)
	}
}

func TestPasswordOpensOnlyItsOwnLink(t *testing.T) {
	s := rules(t)
	word, other, day := "segredo", "outra senha", 24
	if _, ok := ask(s, "a", "GET", "", ""); !ok {
		t.Fatal("sem regra devia abrir")
	}
	set(t, s, "a", &word, nil)
	set(t, s, "b", &word, nil)
	for _, q := range []string{"", "download=1", "view=1", "list=1", "status=1"} {
		if rec, ok := ask(s, "a", "GET", q, ""); ok || q != "status=1" && rec.Code != 401 {
			t.Errorf("?%s passou sem senha (%d)", q, rec.Code)
		}
	}
	if rec, _ := ask(s, "a", "POST", "unlock=1", "errada"); rec.Code != 403 || len(rec.Result().Cookies()) != 0 {
		t.Fatal("a senha errada abriu", rec.Code)
	}
	rec, _ := ask(s, "a", "POST", "unlock=1", word)
	if rec.Code != 204 || len(rec.Result().Cookies()) != 1 {
		t.Fatal("a senha certa nao abriu", rec.Code)
	}
	key := rec.Result().Cookies()[0]
	if _, ok := ask(s, "a", "GET", "download=1", "", key); !ok {
		t.Error("com o cookie devia abrir")
	}
	if _, ok := ask(s, "b", "GET", "", "", &http.Cookie{Name: cookieName("b"), Value: key.Value}); ok {
		t.Error("o cookie de um link nao pode abrir outro")
	}
	set(t, s, "a", nil, &day) // mudar o prazo nao mexe na senha
	if _, ok := ask(s, "a", "GET", "", "", key); !ok {
		t.Error("mudar o prazo fechou a porta")
	}
	set(t, s, "a", &other, nil)
	if _, ok := ask(s, "a", "GET", "", "", key); ok {
		t.Error("mudar a senha tem de fechar a quem ja tinha entrado")
	}
}

func TestTooManyGuessesStop(t *testing.T) {
	s, word := rules(t), "segredo"
	set(t, s, "a", &word, nil)
	for range triesEach {
		ask(s, "a", "POST", "unlock=1", "errada")
	}
	if rec, _ := ask(s, "a", "POST", "unlock=1", word); rec.Code != 429 {
		t.Fatal("devia pedir para esperar", rec.Code)
	}
}

// Pelo gateway todos tem o mesmo endereco: errar 5 vezes nao fecha a porta aos outros.
func TestGatewayVisitorsDoNotLockEachOther(t *testing.T) {
	var tr tries
	for n := range triesAll {
		if !tr.allowed("a", "gateway", true) {
			t.Fatal("parou cedo demais", n)
		}
	}
	if tr.allowed("a", "gateway", true) {
		t.Fatal("devia haver um limite por link")
	}
}

func TestExpiredLinkLooksGone(t *testing.T) {
	s, hour, none := rules(t), 1, 0
	set(t, s, "a", nil, &hour)
	if _, ok := ask(s, "a", "GET", "", ""); !ok {
		t.Fatal("dentro do prazo devia abrir")
	}
	if _, err := s.db.Exec(`UPDATE file_link_rules SET expires_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if rec, ok := ask(s, "a", "GET", "", ""); ok || rec.Code != 404 {
		t.Fatal("fora do prazo", rec.Code)
	}
	set(t, s, "a", nil, &none)
	if _, ok := ask(s, "a", "GET", "", ""); !ok {
		t.Fatal("sem prazo volta a abrir")
	}
}

// Sem base de dados nao se sabe se ha senha: nao abre.
func TestUnknownRuleStaysShut(t *testing.T) {
	db, _ := sql.Open("pgx", "postgres://x@127.0.0.1:1/x?connect_timeout=1")
	defer db.Close()
	if rec, ok := ask(New(db), "a", "GET", "", ""); ok || rec.Code != 503 {
		t.Fatal(rec.Code)
	}
}
