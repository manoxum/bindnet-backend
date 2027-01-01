// Package single e a pagina do link de um so ficheiro: o ficheiro em cima e, em
// baixo, a doca com o nome, o orbe que descarrega e os botoes. Serve os
// ficheiros guardados e os que passam em fluxo pela aba de quem partilha.
// Desenho: docs/propose/designer/explorador-publico, proposta C.
package single

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"html/template"
	"net/http"

	"bindnet/backend/internal/files/naming"
	"bindnet/backend/internal/files/pages"
)

//go:embed page.html
var html string

//go:embed page.css
var css string

//go:embed page.js
var script string

//go:embed sight.js
var sight string

// Look e Sight sao as pecas que a pagina de uma pasta tambem usa: as cores, a doca
// e o orbe, e a maneira de mostrar cada tipo de ficheiro.
func Look() template.CSS { return template.CSS(css) }
func Sight() template.JS { return template.JS(sight) }

// Headers poe os cabecalhos de uma pagina publica. O blob: e para as miniaturas.
func Headers(h http.Header) {
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Security-Policy", policy)
	h.Set("X-Content-Type-Options", "nosniff")
}

var page = template.Must(template.New("single").Parse(html))

// File e o que a pagina sabe do ficheiro. Nunca leva caminhos nem nomes de nos.
type File struct {
	Name      string
	Bytes     int64
	Downloads int
	// Live: vem do aparelho de quem partilha, que se pode desligar; Online diz se esta ligado.
	Live, Online bool
	Rev          int64
}

type facts struct {
	Name    string `json:"name"`
	Bytes   int64  `json:"bytes"`
	Preview string `json:"preview"`
	Live    bool   `json:"live"`
	Online  bool   `json:"online"`
	Rev     int64  `json:"rev"`
}

type view struct {
	Title, Name, About       string
	Gone, Lock, Program, Off bool
	// Preview: vazio sem pre-visualizacao.
	Preview string
	CSS     template.CSS
	Script  template.JS
	Data    template.JS
}

// policy so deixa a pagina buscar o proprio ficheiro; nada de fora.
const policy = "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; img-src 'self' data: blob:; media-src 'self'; frame-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// Serve mostra a pagina do ficheiro.
func Serve(w http.ResponseWriter, f File) {
	f.Name = naming.Visible(f.Name)
	_, kind := pages.IconFor(f.Name)
	preview := pages.PreviewKind(f.Name)
	raw, _ := json.Marshal(facts{f.Name, f.Bytes, preview, f.Live, f.Online, f.Rev}) // escapa < > & : seguro dentro de <script>
	about := kind + " · " + naming.HumanSize(f.Bytes)
	if f.Downloads == 1 {
		about += " · 1 descarga"
	} else if f.Downloads > 1 {
		about += fmt.Sprintf(" · %d descargas", f.Downloads)
	}
	render(w, http.StatusOK, view{Title: f.Name, Name: f.Name, About: about, Preview: preview, Program: kind == "Aplicação", Off: f.Live && !f.Online, Data: template.JS(raw)})
}

// ServeGone diz que o link ja nao serve, igual para ficheiros e pastas.
func ServeGone(w http.ResponseWriter) {
	render(w, http.StatusNotFound, view{Title: "Link indisponível", Gone: true, Data: "null"})
}

// ServeLock pede a senha, sem dizer o que esta do outro lado.
func ServeLock(w http.ResponseWriter) {
	render(w, http.StatusUnauthorized, view{Title: "Partilha com senha", Lock: true, Data: "null"})
}

func render(w http.ResponseWriter, status int, v view) {
	v.CSS, v.Script = template.CSS(css), template.JS(sight+script)
	Headers(w.Header())
	w.WriteHeader(status)
	_ = page.Execute(w, v)
}
