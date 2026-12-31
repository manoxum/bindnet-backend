// Package testboard e o painel de testes, ferramenta interna desligada por
// omissao (BINDNET_TESTBOARD=on): lista os pontos do WORKSTATE.md e guarda o que
// a pessoa viu ao experimentar cada um, em ficheiros em DATA_DIR/testboard.
package testboard

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
)

// Um ficheiro por area; o nome ordena-as no painel (ver README.md).
//
//go:embed catalog/*.json
var catalogFiles embed.FS

var statuses = map[string]string{"todo": "Por fazer", "doing": "Em curso", "done": "Implementado", "installed": "Instalado"}

var outcomes = map[string]string{"works": "Funciona", "partial": "Parcial", "broken": "Não funciona"}

type Item struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
	HowTo  string `json:"howTo"`
	// Seed: o que a pessoa ja disse antes de haver painel.
	Seed []Result `json:"seed,omitempty"`
}

type Area struct {
	Name  string `json:"area"`
	Items []Item `json:"items"`
}

// loadCatalog le o catalogo e recusa identificadores repetidos ou estados desconhecidos.
func loadCatalog(source fs.FS) ([]Area, error) {
	names, err := fs.Glob(source, "catalog/*.json")
	if err != nil {
		return nil, err
	}
	var areas []Area
	seen := map[string]bool{}
	for _, name := range names {
		data, err := fs.ReadFile(source, name)
		if err != nil {
			return nil, err
		}
		var area Area
		if err := json.Unmarshal(data, &area); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		if err := checkArea(area, seen); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		areas = append(areas, area)
	}
	return areas, nil
}

func checkArea(area Area, seen map[string]bool) error {
	if area.Name == "" || len(area.Items) == 0 {
		return fmt.Errorf("area sem nome ou sem pontos")
	}
	for _, item := range area.Items {
		switch {
		case item.ID == "" || item.Title == "" || item.HowTo == "":
			return fmt.Errorf("ponto %q sem id, titulo ou modo de testar", item.ID)
		case seen[item.ID]:
			return fmt.Errorf("id repetido: %s", item.ID)
		case statuses[item.Status] == "":
			return fmt.Errorf("%s: estado desconhecido %q", item.ID, item.Status)
		}
		for _, seed := range item.Seed {
			if outcomes[seed.Result] == "" || seed.At.IsZero() {
				return fmt.Errorf("%s: resultado semeado sem data ou desconhecido", item.ID)
			}
		}
		seen[item.ID] = true
	}
	return nil
}
