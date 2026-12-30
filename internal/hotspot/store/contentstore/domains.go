package contentstore

import (
	"database/sql"
	"strconv"
	"strings"
)

// ReplaceCategoryDomains deixa, numa transacao, os dominios de uma categoria
// iguais aos do sync, escrevendo so o que mudou: apagar e voltar a gravar uma
// lista de milhoes todos os dias enchia o disco (WAL e tabela ao dobro). Uma
// tabela temporaria, que nao passa pelo WAL, leva a lista nova para comparar.
func ReplaceCategoryDomains(db *sql.DB, slug string, domains []string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`CREATE TEMP TABLE wanted_domains (domain text NOT NULL) ON COMMIT DROP`); err != nil {
		return err
	}
	const batchSize = 500
	for start := 0; start < len(domains); start += batchSize {
		if err := insertDomainBatch(tx, domains[start:min(start+batchSize, len(domains))]); err != nil {
			return err
		}
	}
	// Sem contagens, o planeador julga a tabela pequena e compara linha a linha.
	if _, err := tx.Exec(`ANALYZE wanted_domains`); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		DELETE FROM hotspot_content_category_domains d WHERE d.category_slug = $1
		AND NOT EXISTS (SELECT 1 FROM wanted_domains w WHERE w.domain = d.domain)
	`, slug); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		INSERT INTO hotspot_content_category_domains (category_slug, domain)
		SELECT $1, w.domain FROM wanted_domains w WHERE NOT EXISTS
			(SELECT 1 FROM hotspot_content_category_domains d WHERE d.category_slug = $1 AND d.domain = w.domain)
		ON CONFLICT (category_slug, domain) DO NOTHING
	`, slug); err != nil {
		return err
	}
	if _, err := tx.Exec(`
		UPDATE hotspot_content_categories
		SET domain_count = $2, last_synced_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
		WHERE slug = $1
	`, slug, int64(len(domains))); err != nil {
		return err
	}
	return tx.Commit()
}

func insertDomainBatch(tx *sql.Tx, domains []string) error {
	if len(domains) == 0 {
		return nil
	}
	var b strings.Builder
	b.WriteString(`INSERT INTO wanted_domains (domain) VALUES `)
	args := make([]any, len(domains))
	for i, domain := range domains {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString("($" + strconv.Itoa(i+1) + ")")
		args[i] = domain
	}
	_, err := tx.Exec(b.String(), args...)
	return err
}
