package viewer

import (
	"encoding/json"
	"net/http"
	"strconv"

	"bindnet/backend/internal/files/naming"
	"bindnet/backend/internal/files/pages"
	"bindnet/backend/internal/files/relay/hub"
)

type viewerFile struct {
	Path  string `json:"p"`
	Bytes int64  `json:"n"`
	Kind  string `json:"t"`
}

type viewerData struct {
	Name      string       `json:"name"`
	Downloads int          `json:"downloads"`
	Online    bool         `json:"online"`
	Files     []viewerFile `json:"files"`
	// Chips e a linha por baixo do nome na pagina de um so ficheiro.
	Chips []string `json:"chips"`
	Rev   int64    `json:"rev"`
}

// dataOf junta o que a pagina do link mostra: no HTML e em cada atualizacao.
func dataOf(s *hub.Share) viewerData {
	d := viewerData{Name: naming.Visible(s.Name), Downloads: s.Downloads, Online: s.Online, Rev: s.Rev, Files: []viewerFile{}}
	for _, e := range s.Entries {
		d.Files = append(d.Files, viewerFile{Path: e.Path, Bytes: e.Size, Kind: pages.Group(e.Path)})
	}
	_, kind := pages.IconFor(s.Name)
	d.Chips = []string{kind, naming.HumanSize(s.SizeBytes)}
	if s.Downloads > 0 {
		d.Chips = append(d.Chips, plural(s.Downloads, "descarga"))
	}
	return d
}

// ServeList devolve a lista atual, para a pagina se atualizar sem recarregar.
func ServeList(w http.ResponseWriter, s *hub.Share) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(dataOf(s))
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}
