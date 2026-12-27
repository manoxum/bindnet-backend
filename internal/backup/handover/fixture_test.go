package handover

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

const (
	tokenWith    = "11111111-2222-4333-8444-555555555555"
	tokenWithout = "21111111-2222-4333-8444-555555555555"
)

// fixture usa a base descartavel de BINDNET_TEST_DATABASE_URL_A, com as migracoes
// aplicadas. O Bearer do ensaio e o proprio id do token.
func fixture(t *testing.T, build Build) (*Service, *sql.DB, *http.ServeMux) {
	t.Helper()
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL_A")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL_A nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, statement := range []string{
		`DELETE FROM backup_handovers`, `DELETE FROM integration_tokens`, `DELETE FROM backup_config`,
		`INSERT INTO integration_tokens (id, name, token_hash, prefix, expires_at, backup_allowed_at) VALUES
		 ('` + tokenWith + `', 'com', 'h1', 'p1', now() + interval '1 day', now()), ('` + tokenWithout + `', 'sem', 'h2', 'p2', now() + interval '1 day', NULL)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	service := NewService(db, build)
	mux := http.NewServeMux()
	token := func(w http.ResponseWriter, r *http.Request, _ *sql.DB) (string, bool) {
		id := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if id == "" {
			http.Error(w, "sem token", http.StatusUnauthorized)
		}
		return id, id != ""
	}
	service.RegisterIntegrationRoutes(mux, token, func(context.Context, string, string, map[string]any) {})
	return service, db, mux
}

func call(mux *http.ServeMux, token, path, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/integrations/v1"+path, strings.NewReader(body))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	mux.ServeHTTP(recorder, request)
	return recorder
}

func okBuild(context.Context) (string, []byte, error) {
	return "bindnet.bnbk", []byte("cifrado"), nil
}

func stored(sum string, next time.Time) string {
	body, _ := json.Marshal(map[string]any{"status": "stored", "sha256": sum, "destinations": 1, "nextRunAt": next})
	return string(body)
}
