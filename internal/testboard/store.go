package testboard

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

type Attachment struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	// Stored e o nome no disco, ja saneado; nunca vem de um pedido.
	Stored string `json:"stored"`
}

type Result struct {
	ID          string       `json:"id,omitempty"`
	Item        string       `json:"item,omitempty"`
	Result      string       `json:"result"`
	Computer    string       `json:"computer,omitempty"`
	Description string       `json:"description,omitempty"`
	At          time.Time    `json:"at"`
	Files       []Attachment `json:"files,omitempty"`
}

// store guarda o historico num so ficheiro, trocado de uma vez: quem le nao
// precisa do fecho. mu serializa quem escreve.
type store struct {
	dir string
	mu  sync.Mutex
}

func (s *store) index() string { return filepath.Join(s.dir, "results.json") }

func (s *store) attachmentDir(result string) string {
	return filepath.Join(s.dir, "attachments", result)
}

func (s *store) results() ([]Result, error) {
	data, err := os.ReadFile(s.index())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var results []Result
	return results, json.Unmarshal(data, &results)
}

// save grava o historico inteiro; so com mu preso.
func (s *store) save(results []Result) error {
	data, err := json.MarshalIndent(results, "", " ")
	if err != nil {
		return err
	}
	temporary := s.index() + ".tmp"
	if err := os.WriteFile(temporary, data, 0o600); err != nil {
		return err
	}
	return os.Rename(temporary, s.index())
}

func used(results []Result) (total int64) {
	for _, result := range results {
		for _, file := range result.Files {
			total += file.Size
		}
	}
	return total
}
