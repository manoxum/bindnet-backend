package peerca

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
)

// Quem estiver no meio da rede responde com a sua CA; o painel tem de entregar
// a que o no emparelhado deu no emparelhamento.
func TestServesTheCAKeptInThePairing(t *testing.T) {
	kept, forged := testCertificatePEM(t, true), testCertificatePEM(t, true)
	host, port := serveFixed(t, forged)
	handler := serve(func(context.Context) (map[string]string, error) {
		return map[string]string{host: kept}, nil
	})
	ask := func() string {
		response := httptest.NewRecorder()
		handler(response, httptest.NewRequest(http.MethodGet, "/api/mesh/peers/ca?address="+host+"&port="+strconv.Itoa(port), nil))
		if response.Code != http.StatusOK {
			t.Fatalf("estado %d: %s", response.Code, response.Body)
		}
		return response.Body.String()
	}
	if got := ask(); got != kept {
		t.Fatal("entregou a CA que veio agora da rede, não a do emparelhamento")
	}
	// Sem CA guardada (nó conhecido só pelas rotas) continua a ir buscá-la.
	handler = serve(func(context.Context) (map[string]string, error) {
		return map[string]string{host: ""}, nil
	})
	if got := ask(); got != forged {
		t.Fatal("nó sem CA guardada devia ser consultado")
	}
}
