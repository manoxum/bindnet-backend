package main

import (
	"context"
	"log"

	"bindnet/backend/internal/notify"
	"bindnet/backend/internal/notify/push"
)

// pushContact e o que o servico de push ve. E fixo, igual em todas as
// instalacoes, de proposito: o dominio escolhido pela pessoa nao sai daqui.
const pushContact = "https://admin.bindnet.local.com"

// registerPush liga os avisos com o painel fechado.
func registerPush(ctx context.Context, deps featureDeps) {
	service, err := push.NewService(ctx, deps.db, deps.admin, pushContact)
	if err != nil {
		log.Printf("[backend] avisos com o painel fechado indisponiveis: %v", err)
		return
	}
	push.RegisterRoutes(deps.mux, deps.admin, service, deps.audit)
	notify.OnPublish(service.Enqueue)
	go service.Run(ctx)
}
