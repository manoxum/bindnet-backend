package main

import (
	"context"
	"log"

	"bindnet/backend/internal/apps"
	"bindnet/backend/internal/notify"
	"bindnet/backend/internal/notify/push"
)

// registerPush liga os avisos com o painel fechado. O contacto que o servico
// de push ve e o endereco local do painel, igual em todas as instalacoes.
func registerPush(ctx context.Context, deps featureDeps) {
	service, err := push.NewService(ctx, deps.db, deps.admin, apps.AdminURL)
	if err != nil {
		log.Printf("[backend] avisos com o painel fechado indisponiveis: %v", err)
		return
	}
	push.RegisterRoutes(deps.mux, deps.admin, service, deps.audit)
	notify.OnPublish(service.Enqueue)
	go service.Run(ctx)
}
