package contentstore

import "database/sql"

// domainBatch e o que de cada lista fica na memoria de cada vez.
const domainBatch = 5000

// ReplaceCategoryDomains deixa, numa transacao, os dominios de uma categoria
// iguais aos do sync, escrevendo so o que mudou: apagar e voltar a gravar uma
// lista de milhoes todos os dias enchia o disco (WAL e tabela ao dobro). Uma
// tabela temporaria, que nao passa pelo WAL, leva a lista nova para comparar.
// feed entrega os dominios um a um; se falhar, fica a lista anterior. Devolve
// quantos ficaram. Com os ficheiros ligados (ver files.go), grava o da categoria.
func ReplaceCategoryDomains(db *sql.DB, slug string, feed func(add func(string) error) error) (int64, error) {
	if path := domainFile(slug); path != "" {
		return replaceDomainFile(db, slug, path, feed)
	}
	tx, err := db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`CREATE TEMP TABLE wanted_domains (domain text NOT NULL) ON COMMIT DROP`); err != nil {
		return 0, err
	}
	if err := stageDomains(tx, feed); err != nil {
		return 0, err
	}
	// Sem contagens, o planeador julga a tabela pequena e compara linha a linha.
	if _, err := tx.Exec(`ANALYZE wanted_domains`); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`
		DELETE FROM hotspot_content_category_domains d WHERE d.category_slug = $1
		AND NOT EXISTS (SELECT 1 FROM wanted_domains w WHERE w.domain = d.domain)
	`, slug); err != nil {
		return 0, err
	}
	if _, err := tx.Exec(`
		INSERT INTO hotspot_content_category_domains (category_slug, domain)
		SELECT $1, w.domain FROM wanted_domains w WHERE NOT EXISTS
			(SELECT 1 FROM hotspot_content_category_domains d WHERE d.category_slug = $1 AND d.domain = w.domain)
		ON CONFLICT (category_slug, domain) DO NOTHING
	`, slug); err != nil {
		return 0, err
	}
	var count int64
	if err := tx.QueryRow(`
		UPDATE hotspot_content_categories
		SET domain_count = (SELECT count(*) FROM hotspot_content_category_domains WHERE category_slug = $1),
			last_synced_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE slug = $1 RETURNING domain_count
	`, slug).Scan(&count); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, err
	}
	if count > 0 {
		dropDomainFile(slug)
	}
	return count, nil
}

// stageDomains enche a tabela temporaria por lotes, a medida que chegam.
func stageDomains(tx *sql.Tx, feed func(add func(string) error) error) error {
	batch := make([]string, 0, domainBatch)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		_, err := tx.Exec(`INSERT INTO wanted_domains (domain) SELECT unnest($1::text[])`, batch)
		batch = batch[:0]
		return err
	}
	if err := feed(func(domain string) error {
		if batch = append(batch, domain); len(batch) < domainBatch {
			return nil
		}
		return flush()
	}); err != nil {
		return err
	}
	return flush()
}
