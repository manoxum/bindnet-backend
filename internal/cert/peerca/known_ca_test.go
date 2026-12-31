package peerca

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/cert/authority"
)

func TestKnownRouteServesOnlyOwnAndPairedCAs(t *testing.T) {
	own, paired, stranger := testCertificatePEM(t, true), testCertificatePEM(t, true), testCertificatePEM(t, true)
	mux := http.NewServeMux()
	RegisterKnownRoute(mux, known(own, func(context.Context) (map[string]string, error) {
		return map[string]string{"a": paired, "b": ""}, nil
	}))
	ask := func(fingerprint string) (int, string) {
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/mesh/ca/known/"+fingerprint, nil))
		return response.Code, response.Body.String()
	}
	for _, ca := range []string{own, paired} {
		fingerprint, err := authority.Fingerprint(ca)
		if err != nil {
			t.Fatal(err)
		}
		if code, body := ask(strings.ToUpper(fingerprint)); code != http.StatusOK || body != ca {
			t.Fatal("devia entregar a CA conhecida", code)
		}
	}
	other, _ := authority.Fingerprint(stranger)
	for _, fingerprint := range []string{other, "zz", strings.Repeat("0", 64)} {
		if code, _ := ask(fingerprint); code != http.StatusNotFound {
			t.Fatal("entregou uma CA desconhecida", code)
		}
	}
}
