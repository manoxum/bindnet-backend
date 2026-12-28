// Package hostshare partilha por link ficheiros e pastas da pasta do servidor: o proprio backend faz de
// aba dona no relay, sem copiar nada nem precisar de um browser aberto.
package hostshare

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"bindnet/backend/internal/files/hostdir"
	"bindnet/backend/internal/files/relay/hub"
)

const maxEntries = 5000

var errGone = errors.New("isso ja nao esta na pasta do servidor")

// private: os nomes comecados por ponto (configuracoes e chaves) nunca saem.
func private(name string) bool { return strings.HasPrefix(name, ".") }

func visible(name string) bool {
	return !private(path.Base(name)) && len(name) <= 400 && !strings.Contains(name, "\\") && strings.IndexFunc(name, unicode.IsControl) < 0
}

// clean normaliza um caminho relativo a pasta do servidor, sem partes escondidas.
func clean(rel string) (string, error) {
	rel, err := hostdir.CleanFolder(rel)
	if err != nil {
		return "", err
	}
	if rel == "" {
		return ".", nil
	}
	for part := range strings.SplitSeq(rel, "/") {
		if private(part) {
			return "", errors.New("os nomes comecados por ponto nao se partilham")
		}
	}
	return rel, nil
}

// open abre o que se serve (a pasta, ou a do ficheiro) sem sair da pasta do servidor, mesmo com ligacoes
// simbolicas trocadas a meio.
func open(host hostdir.HostDir, rel, kind string) (*os.Root, []hub.Entry, error) {
	base, err := os.OpenRoot(host.Root)
	if err != nil {
		return nil, nil, hostdir.ErrUnavailable
	}
	defer base.Close()
	info, err := base.Lstat(rel)
	if err != nil || info.IsDir() != (kind == "folder") || !info.IsDir() && !info.Mode().IsRegular() {
		return nil, nil, errGone
	}
	folder := rel
	if kind == "file" {
		folder = path.Dir(rel)
	}
	root, err := base.OpenRoot(filepath.FromSlash(folder))
	if err != nil {
		return nil, nil, errGone
	}
	if kind == "file" {
		return root, []hub.Entry{{Path: path.Base(rel), Size: info.Size()}}, nil
	}
	entries, err := scan(root)
	if err != nil {
		root.Close()
		return nil, nil, err
	}
	return root, entries, nil
}

// scan lista so ficheiros normais.
func scan(root *os.Root) ([]hub.Entry, error) {
	entries := []hub.Entry{}
	err := fs.WalkDir(root.FS(), ".", func(name string, item fs.DirEntry, err error) error {
		switch {
		case name == ".":
			return err
		case err != nil:
			return nil
		case !visible(name):
			if item.IsDir() {
				return fs.SkipDir
			}
			return nil
		case !item.Type().IsRegular():
			return nil
		}
		info, err := item.Info()
		if err != nil {
			return nil
		}
		if len(entries) == maxEntries {
			return errors.New("a pasta tem mais de 5000 ficheiros")
		}
		entries = append(entries, hub.Entry{Path: name, Size: info.Size()})
		return nil
	})
	return entries, err
}
