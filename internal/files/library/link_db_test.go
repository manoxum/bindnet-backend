package library

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/files/storage"
)

// A base falhar nao e razao para abrir um link sem perguntar pela senha.
func TestLinkStaysShutWhenTheDatabaseFails(t *testing.T) {
	db, _ := sql.Open("pgx", "postgres://x@127.0.0.1:1/x?connect_timeout=1")
	defer db.Close()
	mux := http.NewServeMux()
	registerFileLinks(mux, storage.NewService(db, nil))
	for _, accept := range []string{"text/html", "*/*"} {
		r := httptest.NewRequest("GET", "/api/files/s/"+strings.Repeat("a", 48), nil)
		r.Header.Set("Accept", accept)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, r)
		if rec.Code != 503 {
			t.Errorf("%s: %d", accept, rec.Code)
		}
	}
}
