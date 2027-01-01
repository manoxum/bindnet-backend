package viewer

import (
	"encoding/json"
	"net/http"
	"strconv"

	"bindnet/backend/internal/files/naming"
	"bindnet/backend/internal/files/pages"
	"bindnet/backend/internal/files/relay/hub"
)

// dataOf junta o que a pagina do link mostra: no HTML e em cada atualizacao.
func dataOf(s *hub.Share) viewerData {
	d := viewerData{Name: s.Name, Folder: s.Kind == "folder", Items: s.Items, Size: naming.HumanSize(s.SizeBytes), Downloads: s.Downloads, Online: s.Online, Rev: s.Rev, Files: []viewerFile{}}
	for i, e := range s.Entries {
		d.Files = append(d.Files, viewerFile{I: i, Path: e.Path, Size: naming.HumanSize(e.Size), Bytes: e.Size, Kind: pages.PreviewKind(e.Path)})
	}
	first := plural(s.Items, "ficheiro")
	if !d.Folder {
		_, first = pages.IconFor(s.Name)
	}
	d.Chips = []string{first, d.Size}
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
