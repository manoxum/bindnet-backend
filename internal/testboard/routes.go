package testboard

import (
	"encoding/json"
	"log"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/platform/config"
)

type board struct {
	areas []Area
	store *store
}

// RegisterRoutes so regista o painel de testes com BINDNET_TESTBOARD=on.
func RegisterRoutes(mux *http.ServeMux, admin *auth.Administrator) {
	if config.Getenv("BINDNET_TESTBOARD", "off") != "on" {
		return
	}
	areas, err := loadCatalog(catalogFiles)
	if err != nil {
		log.Printf("[backend] painel de testes desligado, catalogo invalido: %v", err)
		return
	}
	b := &board{areas: areas, store: &store{dir: filepath.Join(config.DataDir(), "testboard")}}
	b.register(mux, func(next http.HandlerFunc) http.HandlerFunc { return auth.RequireSession(admin, next) })
}

func (b *board) register(mux *http.ServeMux, guard func(http.HandlerFunc) http.HandlerFunc) {
	mux.HandleFunc("GET /api/testboard/status", guard(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, map[string]bool{"enabled": true})
	}))
	mux.HandleFunc("GET /api/testboard", guard(b.list))
	mux.HandleFunc("POST /api/testboard/results", guard(b.submit))
	mux.HandleFunc("GET /api/testboard/files/{result}/{position}", guard(b.download))
	mux.HandleFunc("GET /api/testboard/report.md", guard(b.markdown))
	mux.HandleFunc("GET /api/testboard/report.zip", guard(b.archive))
}

func (b *board) known(id string) bool {
	return slices.ContainsFunc(b.areas, func(area Area) bool {
		return slices.ContainsFunc(area.Items, func(item Item) bool { return item.ID == id })
	})
}

func (b *board) list(w http.ResponseWriter, _ *http.Request) {
	results, err := b.store.results()
	if err != nil {
		fail(w, "ler o historico", err)
		return
	}
	writeJSON(w, map[string]any{"areas": b.areas, "results": results})
}

// download entrega o anexo sempre como descarga: nunca se abre no navegador.
func (b *board) download(w http.ResponseWriter, r *http.Request) {
	results, err := b.store.results()
	if err != nil {
		fail(w, "ler o historico", err)
		return
	}
	position, err := strconv.Atoi(r.PathValue("position"))
	at := slices.IndexFunc(results, func(result Result) bool { return result.ID == r.PathValue("result") })
	if err != nil || at < 0 || position < 0 || position >= len(results[at].Files) {
		http.NotFound(w, r)
		return
	}
	found := results[at].Files[position]
	file, err := os.Open(filepath.Join(b.store.attachmentDir(results[at].ID), found.Stored))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer file.Close()
	attach(w, found.Name, "application/octet-stream")
	http.ServeContent(w, r, "", results[at].At, file)
}

func attach(w http.ResponseWriter, name, contentType string) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
}

func writeJSON(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(value)
}

func fail(w http.ResponseWriter, action string, err error) {
	log.Printf("[backend] painel de testes, falha ao %s: %v", action, err)
	http.Error(w, "falha no painel de testes", http.StatusInternalServerError)
}
