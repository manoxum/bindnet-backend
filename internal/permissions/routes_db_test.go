package permissions

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/pairing"
)

const phoneID = "11111111-2222-4333-8444-555555555555"

type fakePairings struct{}

func (fakePairings) List(context.Context) ([]pairing.Public, error) {
	return []pairing.Public{{Pairing: pairing.Pairing{ID: phoneID, Mobile: true}}}, nil
}

func (fakePairings) SignedMobile(r *http.Request, id string, _ []byte) (pairing.Pairing, error) {
	if r.Header.Get("X-Test") != "signed" {
		return pairing.Pairing{}, errors.New("recusado")
	}
	return pairing.Pairing{ID: id, SharedKey: "00"}, nil
}

func TestTheOwnerChangesAndThePhoneOnlyReads(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, query := range []string{`DELETE FROM mesh_pairings`, `INSERT INTO mesh_pairings (id, role, state, peer_fingerprint, peer_name, mobile) VALUES ('` + phoneID + `', 'issuer', 'active', 'cccccccccccccccc', 'Telefone', true)`} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	changed := 0
	s := &service{db: db, pairings: fakePairings{}, changed: func() { changed++ }}
	put := func(body string) int {
		r, w := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body)), httptest.NewRecorder()
		r.SetPathValue("id", phoneID)
		s.change(w, r)
		return w.Code
	}
	if code := put(`{"values":{"system.hotspot":"on","files.receive":"off"}}`); code != http.StatusOK || changed != 1 {
		t.Fatal(code, changed)
	}
	if code := put(`{"values":{"files.shared":"off","drives.mount":"off"}}`); code != http.StatusBadRequest {
		t.Fatal("o que não é de um celular tem de recusar tudo", code)
	}
	var hotspot bool
	if err := db.QueryRow(`SELECT allowed FROM mesh_mobile_hotspot WHERE pairing_id = $1`, phoneID).Scan(&hotspot); err != nil || !hotspot {
		t.Fatal("a gestão do hotspot continua na tabela dela", err)
	}
	if Allowed(t.Context(), db, phoneID, true, FilesReceive) || !Allowed(t.Context(), db, phoneID, true, FilesShared) {
		t.Fatal("só o que se desligou")
	}
	if got, err := Granted(t.Context(), db, phoneID, SystemHotspot); err != nil || !got {
		t.Fatal(got, err)
	}
	if code := put(`{"values":{"system":"off"}}`); code != http.StatusOK {
		t.Fatal(code)
	}
	if got, _ := Granted(t.Context(), db, phoneID, SystemHotspot); got {
		t.Fatal("o grupo desligado tem de fechar também o que tem tabela própria")
	}
	if err := Grant(t.Context(), db, phoneID, SystemHotspot, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := Granted(t.Context(), db, phoneID, SystemHotspot); !got {
		t.Fatal("dar a permissão pelo cartão próprio tem de valer")
	}
	read := func(signed string) *httptest.ResponseRecorder {
		r, w := httptest.NewRequest(http.MethodGet, "/", nil), httptest.NewRecorder()
		r.SetPathValue("id", phoneID)
		r.Header.Set("X-Test", signed)
		s.signed(w, r)
		return w
	}
	if code := read("").Code; code != http.StatusUnauthorized {
		t.Fatal(code)
	}
	if body := read("signed").Body.String(); !strings.Contains(body, `"editable":false`) || !strings.Contains(body, `"key":"system.hotspot","title":"Gerir o hotspot","kind":"switch","value":"on"`) {
		t.Fatal(body)
	}
	_ = db.Close()
	if Allowed(t.Context(), db, phoneID, true, FilesShared) {
		t.Fatal("com a base a falhar não se deixa")
	}
}
