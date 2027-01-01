package viewer

import (
	"net/http/httptest"
	"strings"
	"testing"

	"bindnet/backend/internal/files/pages"
	"bindnet/backend/internal/files/relay/hub"
)

func TestViewerPageRenders(t *testing.T) {
	rec := httptest.NewRecorder()
	ServePage(rec, &hub.Share{Name: "fotos", Kind: "folder", Items: 1, SizeBytes: 10, Entries: []hub.Entry{{Path: "fotos/<img>.png", Size: 10}}})
	body := rec.Body.String()
	if rec.Code != 200 || !strings.Contains(body, `id="page"`) || strings.Contains(body, "<img>.png") {
		t.Fatalf("pagina invalida (%d); o nome tem de vir escapado", rec.Code)
	}
}

func TestPreviewKind(t *testing.T) {
	for name, want := range map[string]string{"a.PNG": "image", "v.mp4": "video", "s.mp3": "audio", "d.pdf": "pdf", "n.json": "text", "x.exe": "", "semext": ""} {
		if got := pages.PreviewKind(name); got != want {
			t.Errorf("previewKind(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestGroup(t *testing.T) {
	for name, want := range map[string]string{"a.png": "image", "x.EXE": "app", "b.zip": "zip", "c.docx": "office", "d.csv": "text", "e.heic": "rawimage", "semext": ""} {
		if got := pages.Group(name); got != want {
			t.Errorf("Group(%q) = %q, want %q", name, got, want)
		}
	}
}

// Um so ficheiro tem a sua pagina, com o estado do aparelho de quem partilha.
func TestSingleFileHasItsOwnPage(t *testing.T) {
	rec := httptest.NewRecorder()
	ServePage(rec, &hub.Share{Name: "foto.png", Kind: "file", Items: 1, SizeBytes: 10, Entries: []hub.Entry{{Path: "foto.png", Size: 10}}})
	if body := rec.Body.String(); rec.Code != 200 || !strings.Contains(body, `"live":true,"online":false`) || strings.Contains(body, `id="page"`) {
		t.Fatal(rec.Code)
	}
}
