package contentstore

import (
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"

	"bindnet/backend/internal/hotspot/store/contentstore/domainfile"
)

// As categorias com lista publica saem da base para um ficheiro cada uma quando
// a base embutida esta ligada; as manuais e as semeadas ficam na base, porque a
// copia de seguranca precisa dos nomes.

type listFolder struct {
	dir string
	on  bool // as listas publicas gravam-se em ficheiro
}

// lists e a pasta dos ficheiros; nil = nao ha pasta.
var lists atomic.Pointer[listFolder]

var safeSlug = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

// UseDomainFiles liga ou desliga os ficheiros de dominios, uma vez no arranque.
// Desligados, os ficheiros que houver ficam: cada um so se apaga quando a lista
// da categoria estiver gravada na base (ver dropDomainFile). Ligados, mas sem
// poder escrever na pasta, as listas continuam na base e devolve o erro.
func UseDomainFiles(db *sql.DB, dir string, on bool) error {
	lists.Store(&listFolder{dir: dir})
	if on {
		if err := writable(dir); err != nil {
			return err
		}
		// Restos de uma gravacao interrompida pelo fim do processo.
		leftovers, _ := filepath.Glob(filepath.Join(dir, ".build-*"))
		for _, folder := range leftovers {
			_ = os.RemoveAll(folder)
		}
		lists.Store(&listFolder{dir: dir, on: true})
		return nil
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.bnbl"))
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := refreshIntoBase(db, file); err != nil {
			return err
		}
	}
	return nil
}

// refreshIntoBase manda descarregar ja a lista para a base: as linhas que la
// estao ficaram paradas enquanto se usou o ficheiro. Sem lista publica, a base
// ja manda e o ficheiro sobra.
func refreshIntoBase(db *sql.DB, file string) error {
	slug := strings.TrimSuffix(filepath.Base(file), ".bnbl")
	result, err := db.Exec(`UPDATE hotspot_content_categories SET last_synced_at = NULL WHERE slug = $1 AND source_urls <> ''`, slug)
	if err != nil {
		return err
	}
	if found, err := result.RowsAffected(); err != nil || found > 0 {
		return err
	}
	return os.Remove(file)
}

func writable(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	probe, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return err
	}
	_ = probe.Close()
	return os.Remove(probe.Name())
}

func listPath(folder *listFolder, slug string) string {
	if folder == nil || !safeSlug.MatchString(slug) {
		return ""
	}
	return filepath.Join(folder.dir, slug+".bnbl")
}

// domainFile e o ficheiro da categoria, ou vazio se a lista vive na base.
func domainFile(slug string) string {
	if folder := lists.Load(); folder != nil && folder.on {
		return listPath(folder, slug)
	}
	return ""
}

// dropDomainFile apaga, com os ficheiros desligados, o de uma categoria cuja
// lista acabou de ficar gravada na base.
func dropDomainFile(slug string) {
	folder := lists.Load()
	if folder == nil || folder.on {
		return
	}
	if path := listPath(folder, slug); path != "" {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			log.Printf("[backend] ficheiro de bloqueio %s por apagar: %v", slug, err)
		}
	}
}

func replaceDomainFile(db *sql.DB, slug, path string, feed func(add func(string) error) error) (int64, error) {
	count, err := domainfile.Write(path, feed)
	if err != nil {
		return 0, err
	}
	_, err = db.Exec(`UPDATE hotspot_content_categories
		SET domain_count = $2, last_synced_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE slug = $1`, slug, count)
	return count, err
}
