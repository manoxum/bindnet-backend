package signin_test

import (
	"database/sql"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"bindnet/backend/internal/auth/secondstep"
)

func TestOffByDefaultAndOnlyOnAfterACode(t *testing.T) {
	p := open(t)
	session := p.enter(nil)
	var setup struct{ ID, Secret string }
	p.refuses("sem senha", p.post("second-step/code", session, body{"password": "errada"}, nil), http.StatusForbidden)
	p.post("second-step/code", session, with(nil), &setup)
	p.refuses("codigo errado", p.post("second-step/code/confirm", session, body{"id": setup.ID, "code": "000000"}, nil), http.StatusUnprocessableEntity)
	other := p.enter(nil) // continua a entrar so com a senha
	p.refuses("confirmar noutra sessao", p.post("second-step/code/confirm", other, body{"id": setup.ID, "code": "000000"}, nil), http.StatusConflict)
	p.refuses("sem sessao", p.post("second-step/code", nil, with(nil), nil), http.StatusUnauthorized)

	secret, recovery := p.enableCode(session, nil)
	if len(recovery) != 10 {
		t.Fatalf("codigos de recuperacao: %d", len(recovery))
	}
	missing := p.login(nil)
	p.refuses("so com a senha", missing, http.StatusForbidden)
	if missing.Header().Get("Bindnet-Second-Step") != "code, recovery" || !strings.Contains(missing.Body.String(), "atualize-o") {
		t.Fatalf("aviso: %q %q", missing.Header(), missing.Body)
	}
	wrong := p.post("login", nil, body{"username": "admin", "password": "errada", "code": code(secret, 1)}, nil)
	p.refuses("senha errada", wrong, http.StatusUnauthorized)
	if wrong.Header().Get("Bindnet-Second-Step") != "" {
		t.Fatal("quem erra a senha nao pode saber que ha segundo passo")
	}
	p.enter(body{"code": code(secret, 1)[:3] + " " + code(secret, 1)[3:]})
}

func TestACodeServesOnceAndOnlyItsAccount(t *testing.T) {
	p := open(t)
	secret, _ := p.enableCode(p.enter(nil), nil)
	p.refuses("o codigo que confirmou", p.login(body{"code": code(secret, 0)}), http.StatusForbidden)

	next, entered := code(secret, 1), atomic.Int32{}
	var group sync.WaitGroup
	for range 4 { // abaixo do limite de erros, para so contar a repeticao
		group.Go(func() {
			if p.login(body{"code": next}).Code == http.StatusNoContent {
				entered.Add(1)
			}
		})
	}
	group.Wait()
	if entered.Load() != 1 {
		t.Fatalf("o mesmo codigo entrou %d vezes", entered.Load())
	}
	p.later()
	p.refuses("codigo de outra conta", p.login(body{"code": code([]byte("segredo-de-outra-conta"), 0)}), http.StatusForbidden)
	p.refuses("codigo antigo", p.login(body{"code": code(secret, -3)}), http.StatusForbidden)
	if !p.recorded("second_step_refused") {
		t.Fatal("a recusa tem de ficar na auditoria")
	}
}

func TestGuessingStopsButRecoveryStillEnters(t *testing.T) {
	p := open(t)
	secret, recovery := p.enableCode(p.enter(nil), nil)
	p.later()
	for range 5 {
		p.refuses("errado", p.login(body{"code": "000000"}), http.StatusForbidden)
	}
	locked := p.login(body{"code": code(secret, 0)})
	p.refuses("codigo certo durante a espera", locked, http.StatusTooManyRequests)
	if locked.Header().Get("Retry-After") == "" || p.notices[len(p.notices)-1] != "Códigos errados na entrada do painel" {
		t.Fatalf("faltou o prazo ou o aviso: %v", p.notices)
	}
	p.enter(body{"code": strings.ToLower(recovery[0])})
	p.refuses("codigo de recuperacao repetido", p.login(body{"code": recovery[0]}), http.StatusForbidden)
	if !p.recorded("recovery_code_used") {
		t.Fatal("faltou a auditoria")
	}
	var stored string
	if err := p.db.QueryRow(`SELECT string_agg(digest, ' ') || (SELECT secret FROM admin_second_step_totp) FROM admin_second_step_recovery`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, string(secret)) || strings.Contains(strings.ToUpper(stored), strings.ReplaceAll(recovery[1], "-", "")) {
		t.Fatal("segredo ou codigo guardado em claro")
	}
}

// Sem a chave do servidor o codigo temporario deixa de abrir, mas nunca se entra
// so com a senha, e os codigos de recuperacao continuam a servir.
func TestLosingTheKeyFailsClosed(t *testing.T) {
	p := open(t)
	secret, recovery := p.enableCode(p.enter(nil), nil)
	if err := os.Remove(p.keyPath); err != nil {
		t.Fatal(err)
	}
	p.refuses("sem chave", p.login(body{"code": code(secret, 1)}), http.StatusForbidden)
	p.refuses("so com a senha", p.login(nil), http.StatusForbidden)
	p.enter(body{"code": recovery[0]})
	if err := p.step.Reset(t.Context()); err != nil {
		t.Fatal(err)
	}
	p.enter(nil)
}

// Backend novo com a migracao por correr: ninguem fica de fora. Com a base em
// baixo, pelo contrario, nao se entra sem confirmar.
func TestMissingTablesDoNotLockAnyoneOut(t *testing.T) {
	p := open(t)
	p.enter(nil)
	bare, err := sql.Open("pgx", os.Getenv("BINDNET_TEST_DATABASE_URL_A")+"?search_path=sem_tabelas")
	if err != nil {
		t.Fatal(err)
	}
	defer bare.Close()
	if state, err := secondstep.New(bare, p.keyPath).State(t.Context()); err != nil || state.Enabled() {
		t.Fatalf("sem tabelas: %+v %v", state, err)
	}
	p.db.Close()
	p.refuses("base em baixo", p.login(nil), http.StatusServiceUnavailable)
}
