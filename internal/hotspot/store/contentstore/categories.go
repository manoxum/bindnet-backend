package contentstore

import (
	"database/sql"
	"strings"
	"time"
)

// ContentCategory e uma categoria do catalogo. SourceURLs (uma URL por
// linha) sao blocklists publicas em formato hosts; categorias sem
// SourceURLs sao embutidas (dominios semeados pela migration).
type ContentCategory struct {
	Slug         string     `json:"slug"`
	Name         string     `json:"name"`
	SourceURLs   string     `json:"sourceUrls"`
	Enabled      bool       `json:"enabled"`
	LastSyncedAt *time.Time `json:"lastSyncedAt"`
	DomainCount  int64      `json:"domainCount"`
}

func scanContentCategory(row interface{ Scan(...any) error }) (ContentCategory, error) {
	var c ContentCategory
	var lastSynced sql.NullTime
	err := row.Scan(&c.Slug, &c.Name, &c.SourceURLs, &c.Enabled, &lastSynced, &c.DomainCount)
	if lastSynced.Valid {
		c.LastSyncedAt = &lastSynced.Time
	}
	return c, err
}

const contentCategoryColumns = `slug, name, source_urls, enabled, last_synced_at, domain_count`

func ListContentCategories(db *sql.DB) ([]ContentCategory, error) {
	rows, err := db.Query(`SELECT ` + contentCategoryColumns + ` FROM hotspot_content_categories ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ContentCategory{}
	for rows.Next() {
		c, err := scanContentCategory(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func SetContentCategoryEnabled(db *sql.DB, slug string, enabled bool) (bool, error) {
	res, err := db.Exec(`UPDATE hotspot_content_categories SET enabled = $2, updated_at = CURRENT_TIMESTAMP WHERE slug = $1`, slug, enabled)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// ContentCategoriesToSync devolve as categorias habilitadas que tem pelo
// menos uma URL de origem (as embutidas nao sao buscadas).
func ContentCategoriesToSync(db *sql.DB) ([]ContentCategory, error) {
	all, err := ListContentCategories(db)
	if err != nil {
		return nil, err
	}
	out := make([]ContentCategory, 0, len(all))
	for _, c := range all {
		if c.Enabled && strings.TrimSpace(c.SourceURLs) != "" {
			out = append(out, c)
		}
	}
	return out, nil
}
