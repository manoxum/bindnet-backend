package contentstore

import (
	"database/sql"
	"errors"
	"os"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// So numa base descartavel com as migracoes.
func TestReplaceCategoryDomainsWritesOnlyTheChange(t *testing.T) {
	dsn := os.Getenv("BINDNET_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("BINDNET_TEST_DATABASE_URL nao definido")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	stored := func() string {
		var found, count string
		err := db.QueryRow(`SELECT COALESCE(string_agg(domain || '@' || xmin::text, ',' ORDER BY domain), '')
			FROM hotspot_content_category_domains WHERE category_slug = 'malware'`).Scan(&found)
		if err == nil {
			err = db.QueryRow(`SELECT domain_count::text FROM hotspot_content_categories WHERE slug = 'malware'`).Scan(&count)
		}
		if err != nil {
			t.Fatal(err)
		}
		return count + " " + found
	}
	replace := func(domains ...string) {
		_, err := ReplaceCategoryDomains(db, "malware", func(add func(string) error) error {
			for _, domain := range domains {
				if err := add(domain); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	replace("a.test", "b.test")
	before := stored()
	kept := before[strings.Index(before, "a.test@"):strings.Index(before, ",")]
	replace("a.test", "c.test", "c.test")
	after := stored()
	// O que ficou e a mesma linha (mesmo xmin), o que saiu saiu e o repetido entra uma vez.
	if !strings.Contains(after, kept) || strings.Contains(after, "b.test") || strings.Count(after, "c.test") != 1 {
		t.Fatalf("antes %q depois %q", before, after)
	}
	// Uma descarga que parte a meio deixa a lista como estava.
	failed := errors.New("ligacao caiu")
	_, err = ReplaceCategoryDomains(db, "malware", func(add func(string) error) error {
		_ = add("d.test")
		return failed
	})
	if !errors.Is(err, failed) || stored() != after {
		t.Fatalf("%v %q", err, stored())
	}
}
