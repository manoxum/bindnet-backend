package copies

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newClient(t *testing.T, key string, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	return &Client{HTTP: server.Client(), Source: func(context.Context) (string, string, error) {
		return strings.TrimPrefix(server.URL, "https://"), key, nil
	}}
}

func TestReadChecksSumAndSendsKey(t *testing.T) {
	sum := sha256.Sum256([]byte("cifrado"))
	announced := hex.EncodeToString(sum[:])
	client := newClient(t, "chave", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer chave" || r.URL.Path != path+"/copia-0001/download" {
			t.Errorf("pedido inesperado: %s", r.URL.Path)
		}
		w.Header().Set("X-Backup-Sha256", announced)
		_, _ = w.Write([]byte("cifrado"))
	})
	if data, err := client.Read(context.Background(), "copia-0001"); err != nil || string(data) != "cifrado" {
		t.Fatalf("Read = %q, %v", data, err)
	}
	announced = strings.Repeat("0", 64)
	if _, err := client.Read(context.Background(), "copia-0001"); err == nil {
		t.Fatal("soma diferente devia falhar")
	}
	for _, id := range []string{"", "../../segredo", "a b c d e f g"} {
		if _, err := client.Read(context.Background(), id); err == nil {
			t.Fatalf("id %q devia ser recusado", id)
		}
	}
}

func TestListFailures(t *testing.T) {
	status, body := http.StatusOK, `[{"id":"copia-0001","name":"a.bnbk","sizeBytes":5,"createdAt":"2026-01-01T00:00:00Z"}]`
	handler := func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
	client := newClient(t, "chave", handler)
	if list, err := client.List(context.Background()); err != nil || len(list) != 1 || list[0].SizeBytes != 5 {
		t.Fatalf("List = %+v, %v", list, err)
	}
	body = `{"nao":"lista"`
	if _, err := client.List(context.Background()); err == nil {
		t.Fatal("resposta partida devia falhar")
	}
	status = http.StatusUnauthorized
	if _, err := client.List(context.Background()); err != errKey {
		t.Fatalf("401 = %v", err)
	}
	if list, err := newClient(t, "", handler).List(context.Background()); err != nil || len(list) != 0 {
		t.Fatalf("sem chave nao ha pedido: %+v, %v", list, err)
	}
}
