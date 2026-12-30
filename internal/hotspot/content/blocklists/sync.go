// content/blocklists/sync.go baixa as blocklists publicas das categorias
// (formato hosts) e materializa os dominios em
// hotspot_content_category_domains. Roda como loop de fundo (cadencia
// longa), logo que um plano ou o filtro passa a usar uma, e sob gatilho manual (POST .../categories/{slug}/sync). O
// backend tem egress de internet e Postgres; nao adiciona dependencia
// nova (net/http + bufio da stdlib).
package blocklists

import (
	"database/sql"
	"errors"
	"log"
	"sync"
	"time"

	"bindnet/backend/internal/hotspot/store/contentstore"
)

const (
	// refreshAfter evita re-baixar listas gigantes a cada restart.
	refreshAfter = 20 * time.Hour
	// checkEvery apanha o que muda sem aviso (copia de seguranca reposta);
	// retryAfter e a espera depois de uma descarga falhada.
	checkEvery = time.Minute
	retryAfter = 5 * time.Minute
	bootDelay  = 30 * time.Second
)

var (
	wake = make(chan struct{}, 1)
	// syncing: uma lista de cada vez, para o loop e o botao nao se cruzarem.
	syncing sync.Mutex
	// failures: a ultima falha de cada categoria (slug), ate correr bem.
	failures sync.Map
)

type failure struct {
	at      time.Time
	message string
}

// Wake pede que se veja ja o que falta: mudou o que os planos ou o filtro usam.
func Wake() {
	failures.Range(func(slug, found any) bool {
		failures.Store(slug, failure{message: found.(failure).message})
		return true
	})
	select {
	case wake <- struct{}{}:
	default:
	}
}

// lastFailure e a razao de a categoria estar por chegar, se houve falha.
func lastFailure(slug string) string {
	if found, ok := failures.Load(slug); ok {
		return found.(failure).message
	}
	return ""
}

// StartSyncLoop descarrega as categorias em uso: as que faltam logo que se
// pedem, as outras uma vez por dia. A primeira volta espera um pouco pelo resto
// do arranque.
func StartSyncLoop(db *sql.DB) {
	delay := bootDelay
	for {
		select {
		case <-wake:
		case <-time.After(delay):
		}
		delay = checkEvery
		syncDue(db)
	}
}

func syncDue(db *sql.DB) {
	cats, err := contentstore.ContentCategoriesToSync(db)
	if err != nil {
		log.Printf("[backend] sync de conteudo: falha ao listar categorias: %v", err)
		return
	}
	for _, cat := range cats {
		if found, ok := failures.Load(cat.Slug); ok && time.Since(found.(failure).at) < retryAfter {
			continue
		}
		if cat.Ready && cat.LastSyncedAt != nil && time.Since(*cat.LastSyncedAt) < refreshAfter {
			continue
		}
		if err := syncContentCategory(db, cat); err != nil {
			log.Printf("[backend] sync da categoria %s falhou: %v", cat.Slug, err)
		}
	}
}

// syncContentCategory baixa todas as URLs de origem da categoria direto para a
// base, que junta os repetidos: a lista nunca fica inteira na memoria.
func syncContentCategory(db *sql.DB, cat contentstore.ContentCategory) error {
	syncing.Lock()
	defer syncing.Unlock()
	count, err := contentstore.ReplaceCategoryDomains(db, cat.Slug, func(add func(string) error) error {
		received := 0
		for _, url := range splitSourceURLs(cat.SourceURLs) {
			if err := fetchHostsDomains(url, func(domain string) error {
				received++
				return add(domain)
			}); err != nil {
				return err
			}
		}
		// Uma resposta vazia tiraria a protecao sem ninguem dar por isso.
		if received == 0 {
			return errors.New("a lista veio vazia")
		}
		return nil
	})
	if err != nil {
		failures.Store(cat.Slug, failure{at: time.Now(), message: err.Error()})
		return err
	}
	failures.Delete(cat.Slug)
	log.Printf("[backend] categoria de conteudo %s sincronizada: %d dominio(s)", cat.Slug, count)
	return nil
}
