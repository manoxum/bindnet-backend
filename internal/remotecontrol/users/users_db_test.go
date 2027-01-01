package users

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/permissions"
	"bindnet/backend/internal/remotecontrol/users/agreement"
)

const (
	home   = "11111111-2222-4333-8444-555555555555"
	office = "22222222-2222-4333-8444-555555555555"
	shop   = "33333333-2222-4333-8444-555555555555"
	first  = "senha-da-marta-1"
	second = "senha-do-suporte-2"
)

func start(t *testing.T) *Store {
	t.Helper()
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	run(t, db, `DELETE FROM mesh_pairings; DELETE FROM mesh_access_password; DELETE FROM panel_config WHERE key = 'remote_standard_agreement'`)
	for id, name := range map[string]string{home: "Casa", office: "Escritório", shop: "Loja"} {
		run(t, db, `INSERT INTO mesh_pairings (id, role, state, peer_fingerprint, peer_name) VALUES ($1::uuid, 'issuer', 'active', left($1::text, 8) || 'cccccccc', $2)`, id, name)
	}
	return New(db)
}

func run(t *testing.T, db *sql.DB, query string, args ...any) {
	t.Helper()
	if _, err := db.Exec(query, args...); err != nil {
		t.Fatal(err)
	}
}

// try tenta entrar com um segredo, como se a prova viesse de node.
func try(t *testing.T, s *Store, node, secret string, near bool) (string, error) {
	t.Helper()
	key := Derived(secret, node)
	u, _, err := s.Match(context.Background(), Asked{Node: node, Near: near, Proves: func(stored string) (bool, error) { return stored == key, nil }})
	return u.Name, err
}

// Nada do que entrava antes deixa de entrar, com o mesmo acesso e o mesmo bloqueio; e uma so vez.
func TestWhatOpenedBeforeStillOpens(t *testing.T) {
	s, ctx := start(t), context.Background()
	const central = "44444444-2222-4333-8444-555555555555"
	run(t, s.db, `INSERT INTO mesh_access_password (id, name, secret, pin, screen) VALUES ($1::uuid, 'Família', $2, '482913', true)`, central, first)
	run(t, s.db, `INSERT INTO mesh_remote_password (pairing_id, access_key, pin_key, screen, password_id) VALUES ($1::uuid, $2, $3, true, $4::uuid)`, home, Derived(first, home), Derived("482913", home), central)
	run(t, s.db, `INSERT INTO mesh_remote_password (pairing_id, access_key, screen) VALUES ($1::uuid, $2, false)`, office, Derived(second, office))
	run(t, s.db, `INSERT INTO mesh_remote_password (pairing_id, access_key, locked_until) VALUES ($1::uuid, $2, $3)`, shop, Derived(second, shop), time.Now().Add(time.Hour))
	for range 2 {
		if all, err := s.List(ctx); err != nil || len(all) != 3 {
			t.Fatal(len(all), err)
		}
	}
	for _, c := range [][3]string{{home, first, "Família"}, {home, "482913", "Família"}, {office, second, "Escritório"}} {
		if who, err := try(t, s, c[0], c[1], true); err != nil || who != c[2] {
			t.Fatal(who, err)
		}
	}
	if _, err := try(t, s, shop, second, false); !errors.Is(err, ErrLocked) {
		t.Fatal("o bloqueio perdeu-se", err)
	}
	all, _ := s.List(ctx)
	for _, u := range all {
		if want := (agreement.Rights{Pointer: true, Display: true, Screen: u.Name == "Família"}); u.Rights != want || u.Agreement != OwnAgreement {
			t.Fatalf("%s: %+v", u.Name, u)
		}
	}
	// A versao anterior troca a senha do no: volta a passar, e a de antes deixa de servir.
	run(t, s.db, `UPDATE mesh_remote_password SET access_key = $2, password_id = NULL, updated_at = clock_timestamp() WHERE pairing_id = $1::uuid`, office, Derived(first, office))
	if _, err := try(t, s, office, second, false); err == nil {
		t.Fatal("a senha trocada ainda abre")
	}
	if _, err := try(t, s, office, first, false); err != nil {
		t.Fatal(err)
	}
}

func TestSeveralUsersFromTheSameNode(t *testing.T) {
	s, ctx := start(t), context.Background()
	live := map[string]bool{home: true, office: true, shop: false}
	save := func(id string, in Input) (User, error) { return s.Save(ctx, id, in, live) }
	marta, err := save("", Input{Name: "Marta", Enabled: true, Password: first, PIN: "482913", AnyNode: true, Agreement: FollowsStandard})
	if err != nil {
		t.Fatal(err)
	}
	support := Input{Name: "Suporte", Enabled: true, Password: second, Nodes: []string{office}, Agreement: OwnAgreement, Own: agreement.Choices{agreement.Pointer: permissions.Off, agreement.Screen: permissions.On}}
	helper, err := save("", support)
	if err != nil || len(helper.Own) != 1 || helper.Rights.Pointer || !helper.Rights.Screen {
		t.Fatalf("so se guarda a diferença: %+v %v", helper, err)
	}
	if who, err := try(t, s, office, second, false); err != nil || who != "Suporte" {
		t.Fatal(who, err)
	}
	if _, err := try(t, s, home, second, false); err == nil {
		t.Fatal("o suporte entrou de um nó que não é dele")
	}
	if _, err := save("", Input{Name: "Outro", Password: first, Nodes: []string{office}, Agreement: FollowsStandard}); !errors.Is(err, errSameSecret) {
		t.Fatal("dois com a mesma senha no mesmo nó", err)
	}
	if _, err := save("", Input{Name: "Outro", Password: "senha-do-outro-3", Nodes: []string{shop}, Agreement: FollowsStandard}); !errors.Is(err, ErrNotTrusted) {
		t.Fatal(err)
	}
	// O padrao muda para quem o segue; a diferenca do outro fica.
	if err := agreement.SaveStandard(ctx, s.db, agreement.Choices{agreement.Screen: permissions.Off}); err != nil {
		t.Fatal(err)
	}
	if now, _, _ := s.Find(ctx, marta.ID); now.Rights.Screen || !now.Rights.Pointer {
		t.Fatalf("%+v", now)
	}
	// Suspenso nao entra; retirada a senha, fica o PIN, so de perto.
	next := marta.Input()
	next.Enabled, next.DropPassword = false, true
	if _, err := save(marta.ID, next); err != nil {
		t.Fatal(err)
	}
	if _, err := try(t, s, home, "482913", true); !errors.Is(err, ErrNobody) {
		t.Fatal(err)
	}
	next.Enabled = true
	_, err = save(marta.ID, next)
	if _, wrong := try(t, s, home, first, true); err != nil || wrong == nil {
		t.Fatal("a senha retirada ainda abre", err)
	}
	if who, err := try(t, s, home, "482913", true); err != nil || who != "Marta" {
		t.Fatal(who, err)
	}
	if err := s.Delete(ctx, helper.ID); err != nil {
		t.Fatal(err)
	}
	if count, err := s.SuspendAll(ctx); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}
