package blobstore

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Link da um segundo nome ao mesmo conteudo, sem o copiar: os objetos nunca se
// alteram no sitio (Put troca o ficheiro), por isso os dois ficam independentes.
// Um destino que ja exista e o mesmo pedido outra vez e nao e erro.
func (s *Store) Link(bucket, key, toBucket, toKey string) error {
	from, err := s.path(bucket, key)
	if err != nil {
		return err
	}
	to, err := s.path(toBucket, toKey)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}
	if err := os.Link(from, to); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return nil
}

// Keys lista os objetos da raiz de um bucket (sem subpastas).
func (s *Store) Keys(bucket string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(s.root, bucket))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	keys := []string{}
	for _, entry := range entries {
		if !entry.IsDir() {
			keys = append(keys, entry.Name())
		}
	}
	return keys, err
}
