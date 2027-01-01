// Package viewer e a pagina do link de uma pasta: Inicio, Galeria e Lista com a
// mesma doca. Um so ficheiro tem a pagina de pages/single.
// Desenho: docs/propose/designer/explorador-publico, proposta D.
package viewer

import (
	_ "embed"
	"encoding/json"
	"html/template"
	"net/http"

	"bindnet/backend/internal/files/pages/single"
	"bindnet/backend/internal/files/relay/hub"
)

var (
	//go:embed assets/page.html
	html string
	//go:embed assets/folder.css
	css string
	//go:embed assets/data.js
	dataScript string
	//go:embed assets/pictures.js
	picturesScript string
	//go:embed assets/parts.js
	partsScript string
	//go:embed assets/modes.js
	modesScript string
	//go:embed assets/acts.js
	actsScript string
	//go:embed assets/live.js
	liveScript string
)

var page = template.Must(template.New("folder").Parse(html))

type view struct {
	Title        string
	CSS          template.CSS
	Data, Script template.JS
}

// ServePage mostra a pagina de uma partilha (ou «ja nao funciona»).
func ServePage(w http.ResponseWriter, s *hub.Share) {
	if s == nil {
		single.ServeGone(w)
		return
	}
	if s.Kind != "folder" {
		single.Serve(w, single.File{Name: s.Name, Bytes: s.SizeBytes, Downloads: s.Downloads, Live: true, Online: s.Online, Rev: s.Rev})
		return
	}
	d := dataOf(s)
	raw, _ := json.Marshal(d) // escapa < > & : seguro dentro de <script>
	single.Headers(w.Header())
	_ = page.Execute(w, view{Title: d.Name, CSS: single.Look() + template.CSS(css), Data: template.JS(raw),
		Script: single.Sight() + template.JS(dataScript+picturesScript+partsScript+modesScript+actsScript+liveScript)})
}
