package contentstore

import (
	"database/sql"
	"strings"
	"time"

	"bindnet/backend/internal/hotspot/store/contentstore/domainfile"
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
	// Used: algum plano ou o filtro geral ligado refere-a. Ready: ha dominios
	// gravados. Sem eles a categoria nao protege ninguem.
	Used      bool   `json:"used"`
	Ready     bool   `json:"ready"`
	SyncError string `json:"syncError,omitempty"`
}

func scanContentCategory(row interface{ Scan(...any) error }) (ContentCategory, error) {
	var c ContentCategory
	var lastSynced sql.NullTime
	err := row.Scan(&c.Slug, &c.Name, &c.SourceURLs, &c.Enabled, &lastSynced, &c.DomainCount, &c.Used, &c.Ready)
	if lastSynced.Valid {
		c.LastSyncedAt = &lastSynced.Time
	}
	// Uma lista publica em ficheiro so esta pronta se o ficheiro se puder ler:
	// um danificado volta a descarregar-se.
	if path := domainFile(c.Slug); path != "" && strings.TrimSpace(c.SourceURLs) != "" {
		c.Ready = domainfile.Check(path) == nil
	}
	if !c.Ready {
		c.DomainCount = 0
	}
	return c, err
}

// categoryList: o dns-provider bloqueia doh_bypass em todos os planos, e le as
// categorias do filtro geral separadas por virgulas ou espacos. O ORDER BY de
// ready obriga a usar o indice (slug, dominio): com EXISTS o PostgreSQL le a
// tabela inteira, milhoes de linhas, a cada pedido.
const categoryList = `
	SELECT slug, name, source_urls, enabled, last_synced_at, domain_count, used, ready
	FROM (SELECT c.*,
		EXISTS (SELECT 1 FROM hotspot_content_rules r WHERE r.kind = 'category' AND r.value = c.slug)
		OR EXISTS (SELECT 1 FROM dns_global_filter f WHERE f.id = 1 AND f.enabled
			AND c.slug = ANY (regexp_split_to_array(lower(f.block_categories), '[,[:space:]]+')))
		OR (c.slug = 'doh_bypass' AND EXISTS (SELECT 1 FROM hotspot_content_plans)) AS used,
		(SELECT d.domain FROM hotspot_content_category_domains d WHERE d.category_slug = c.slug
			ORDER BY d.domain LIMIT 1) IS NOT NULL AS ready
		FROM hotspot_content_categories c) listed
	ORDER BY name`

func ListContentCategories(db *sql.DB) ([]ContentCategory, error) {
	rows, err := db.Query(categoryList)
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

// ContentCategoriesToSync devolve as categorias em uso, com pelo menos uma URL
// de origem (as embutidas nao sao buscadas), que estejam habilitadas ou ainda
// sem lista: o dns-provider bloqueia pelas regras dos planos mesmo desabilitada,
// e sem lista nao bloquearia nada. As que deixam de se usar guardam os dominios.
func ContentCategoriesToSync(db *sql.DB) ([]ContentCategory, error) {
	all, err := ListContentCategories(db)
	if err != nil {
		return nil, err
	}
	out := make([]ContentCategory, 0, len(all))
	for _, c := range all {
		if (c.Enabled || !c.Ready) && c.Used && strings.TrimSpace(c.SourceURLs) != "" {
			out = append(out, c)
		}
	}
	return out, nil
}
