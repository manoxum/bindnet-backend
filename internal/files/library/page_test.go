package library

import (
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/files/storage"
)

func viewed(name, body, part string) *httptest.ResponseRecorder {
	r, rec := httptest.NewRequest("GET", "/api/files/s/x?view=1", nil), httptest.NewRecorder()
	if part != "" {
		r.Header.Set("Range", part)
	}
	serveView(rec, r, storage.File{Name: name, ContentType: "text/html"}, strings.NewReader(body))
	return rec
}

// Um ficheiro guardado mostra-se na pagina sem nunca correr o que traz.
func TestStoredViewIsInlineAndSafe(t *testing.T) {
	rec := viewed("nota.html", "<script>alert(1)</script>", "")
	h := rec.Header()
	if rec.Code != 200 || h.Get("Content-Type") != "text/plain; charset=utf-8" || !strings.HasPrefix(h.Get("Content-Disposition"), "inline") {
		t.Fatal(rec.Code, h)
	}
	if !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("falta a CSP com sandbox ou o nosniff")
	}
	if rec := viewed("dados.exe", "abc", ""); rec.Code != 415 {
		t.Errorf("sem pre-visualizacao devia dar 415, deu %d", rec.Code)
	}
}

// Um video salta para o meio, e de um texto grande so se pede o inicio.
func TestStoredViewServesParts(t *testing.T) {
	if rec := viewed("v.mp4", "0123456789", "bytes=2-4"); rec.Code != 206 || rec.Body.String() != "234" {
		t.Fatal(rec.Code, rec.Body.String())
	}
}
