package library

import (
	"io"
	"mime"
	"net/http"
	"time"

	"bindnet/backend/internal/files/naming"
	"bindnet/backend/internal/files/pages"
	"bindnet/backend/internal/files/pages/single"
	"bindnet/backend/internal/files/storage"
)

// serveFilePage mostra a pagina de um ficheiro (ou «indisponivel»).
func serveFilePage(w http.ResponseWriter, f *storage.File) {
	if f == nil {
		single.ServeGone(w)
		return
	}
	single.Serve(w, single.File{Name: f.Name, Bytes: f.SizeBytes, Downloads: f.Downloads})
}

// serveView mostra o ficheiro dentro da pagina: o tipo sai da extensao (texto
// sempre como texto, nunca HTML), nada do conteudo corre e nao conta como descarga.
func serveView(w http.ResponseWriter, r *http.Request, f storage.File, body io.ReadSeeker) {
	name := naming.CleanName(f.Name)
	kind := pages.PreviewKind(name)
	if kind == "" {
		http.Error(w, "sem pre-visualizacao para este tipo de ficheiro", http.StatusUnsupportedMediaType)
		return
	}
	h := w.Header()
	h.Set("Content-Type", pages.ViewContentType(name, kind))
	h.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": name}))
	pages.Harmless(h, kind)
	http.ServeContent(w, r, "", time.Time{}, body)
}
