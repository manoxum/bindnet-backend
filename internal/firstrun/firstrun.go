// Package firstrun trata o primeiro arranque: enquanto nao ha administrador, o
// backend serve so o assistente e nao provisiona dominios, certificados de
// sites nem zonas DNS. Depois fixa o dominio base para o resto do arranque.
package firstrun

import (
	"context"
	"database/sql"
	"errors"
	"log"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/platform/config"
	"bindnet/backend/internal/platform/domain"
	"bindnet/backend/internal/workerapi"
)

// Options e o que o primeiro arranque precisa do resto do backend.
type Options struct {
	DB     *sql.DB
	Worker *workerapi.Client
	CAPEM  string
}

// Prepare devolve o administrador, esperando pelo assistente se for preciso, e
// deixa o dominio base escolhido em domain.
func Prepare(ctx context.Context, o Options) (*auth.Administrator, error) {
	admin, err := auth.LoadOrCreate()
	if errors.Is(err, auth.ErrNotConfigured) {
		log.Println("[backend] instalacao por configurar: abra http://localhost neste computador")
		admin, err = wizard(ctx, o)
	}
	if err != nil {
		return nil, err
	}
	value, err := chosenDomain(ctx, o.DB)
	if err != nil {
		return nil, err
	}
	domain.Set(value)
	go keepSite(ctx, o.Worker, redirectSite(domain.AdminURL()))
	return admin, nil
}

// chosenDomain le o dominio gravado. Sem nenhum (administrador vindo do
// ambiente, sem assistente), fica o de BASE_DOMAIN ou o de sempre.
func chosenDomain(ctx context.Context, db *sql.DB) (string, error) {
	value, err := domain.Load(ctx, db)
	if err != nil {
		return "", err
	}
	if value != "" {
		return domain.Parse(value)
	}
	value, err = domain.Parse(config.Getenv(domain.Key, domain.Legacy))
	if err != nil {
		return "", err
	}
	return value, domain.Save(ctx, db, value)
}
