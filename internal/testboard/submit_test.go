package testboard

import (
	"archive/zip"
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer(t *testing.T) (*board, *http.ServeMux) {
	b := &board{store: &store{dir: t.TempDir() + "/testboard"},
		areas: []Area{{Name: "A", Items: []Item{{ID: "p1", Title: "Ponto", Status: "done", HowTo: "h"}}}}}
	mux := http.NewServeMux()
	b.register(mux, func(next http.HandlerFunc) http.HandlerFunc { return next })
	return b, mux
}

func post(mux *http.ServeMux, item, outcome, file string, content []byte, header bool) *httptest.ResponseRecorder {
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	_ = form.WriteField("result", outcome)
	_ = form.WriteField("description", "linha 1\n## linha 2")
	part, _ := form.CreateFormFile("files", file)
	_, _ = part.Write(content)
	_ = form.Close()
	request := httptest.NewRequest("POST", "/api/testboard/results?item="+item, &body)
	request.Header.Set("Content-Type", form.FormDataContentType())
	if header {
		request.Header.Set(csrfHeader, "1")
	}
	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, request)
	return answer
}

func get(mux *http.ServeMux, path string) *httptest.ResponseRecorder {
	answer := httptest.NewRecorder()
	mux.ServeHTTP(answer, httptest.NewRequest("GET", path, nil))
	return answer
}

func TestSubmitDownloadAndExport(t *testing.T) {
	b, mux := testServer(t)
	if answer := post(mux, "p1", "partial", "../../../x.html", []byte("<script>"), true); answer.Code != 200 {
		t.Fatal(answer.Code, answer.Body)
	}
	results, err := b.store.results()
	if err != nil || len(results) != 1 || results[0].Files[0].Stored != "1-x.html" {
		t.Fatal(results, err)
	}
	file := get(mux, "/api/testboard/files/"+results[0].ID+"/0")
	if file.Body.String() != "<script>" || file.Header().Get("Content-Type") != "application/octet-stream" ||
		!strings.HasPrefix(file.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("o anexo tem de sair como descarga", file.Header())
	}
	markdown := get(mux, "/api/testboard/report.md").Body.String()
	if !strings.Contains(markdown, "Parcial") || !strings.Contains(markdown, "> ## linha 2") {
		t.Fatal(markdown)
	}
	packed := get(mux, "/api/testboard/report.zip").Body.Bytes()
	archive, err := zip.NewReader(bytes.NewReader(packed), int64(len(packed)))
	if err != nil || len(archive.File) != 2 {
		t.Fatal(err)
	}
}

func TestSubmitRefuses(t *testing.T) {
	b, mux := testServer(t)
	for name, answer := range map[string]*httptest.ResponseRecorder{
		"sem cabecalho":      post(mux, "p1", "works", "a", nil, false),
		"ponto desconhecido": post(mux, "zz", "works", "a", nil, true),
		"resultado errado":   post(mux, "p1", "talvez", "a", []byte("x"), true),
		"ficheiro grande":    post(mux, "p1", "broken", "a", make([]byte, maxFileBytes+1), true),
	} {
		if answer.Code < 400 {
			t.Errorf("%s: aceite", name)
		}
	}
	if results, _ := b.store.results(); len(results) != 0 {
		t.Fatal("nada devia ter ficado", results)
	}
}

func TestSafeName(t *testing.T) {
	for given, want := range map[string]string{`C:\a\..\foto.png`: "foto.png", "..": "ficheiro", ".env": "env",
		"a\x00b\n.txt": "a_b_.txt", "relatório (1).pdf": "relatório (1).pdf"} {
		if got := safeName(given); got != want {
			t.Errorf("safeName(%q) = %q, esperava %q", given, got, want)
		}
	}
	if long := safeName(strings.Repeat("é", 300) + ".png"); len(long) > maxNameBytes || !strings.HasSuffix(long, ".png") {
		t.Error("nome longo mal cortado", long)
	}
}
