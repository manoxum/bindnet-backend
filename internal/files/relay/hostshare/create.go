package hostshare

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
)

// Listing e um nivel da pasta do servidor, para escolher o que partilhar.
type Listing struct {
	Available bool     `json:"available"`
	Root      string   `json:"root"`
	Path      string   `json:"path"`
	Folders   []string `json:"folders"`
	Files     []string `json:"files"`
}

const maxListed = 1000

func (s *Service) Browse(rel string) (Listing, error) {
	listing := Listing{Available: s.host.Available(), Root: s.host.Label, Folders: []string{}, Files: []string{}}
	rel, err := clean(rel)
	if err != nil || !listing.Available {
		return listing, err
	}
	listing.Path = rel
	root, err := os.OpenRoot(s.host.Root)
	if err != nil {
		return listing, err
	}
	defer root.Close()
	items, err := fs.ReadDir(root.FS(), rel)
	if err != nil {
		return listing, errGone
	}
	for _, item := range items[:min(len(items), maxListed)] {
		switch {
		case !visible(item.Name()):
		case item.IsDir():
			listing.Folders = append(listing.Folders, item.Name())
		case item.Type().IsRegular():
			listing.Files = append(listing.Files, item.Name())
		}
	}
	slices.Sort(listing.Folders)
	return listing, nil
}

// Share cria o link de um ficheiro ou de uma pasta da pasta do servidor.
func (s *Service) Share(ctx context.Context, rel string, public bool) (string, error) {
	rel, err := clean(rel)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(filepath.Join(s.host.Root, filepath.FromSlash(rel)))
	if err != nil {
		return "", errGone
	}
	kind, name := "file", path.Base(rel)
	if info.IsDir() {
		kind = "folder"
	}
	if rel == "." {
		name = "Bindnet"
	}
	root, entries, err := open(s.host, rel, kind)
	if err != nil {
		return "", err
	}
	root.Close()
	if len(entries) == 0 {
		return "", errors.New("a pasta nao tem ficheiros que se possam partilhar")
	}
	share, err := s.hub.Register(ClientID, name, kind, entries)
	if err != nil {
		return "", err
	}
	_, err = s.db.ExecContext(ctx, `INSERT INTO file_host_shares (id, token, path, name, kind, public_link) VALUES ($1, $2, $3, $4, $5, $6)`,
		share.ID, share.Token, rel, share.Name, kind, public)
	if err != nil {
		s.hub.Remove(share.ID)
		return "", err
	}
	s.hub.SetPublic(share.ID, public)
	return share.ID, nil
}
