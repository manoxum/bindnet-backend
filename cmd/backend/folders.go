package main

import (
	"context"
	"time"

	"bindnet/backend/internal/folders"
	"bindnet/backend/internal/folders/api"
)

// registerFolders liga as pastas partilhadas entre nos: rotas e o ciclo que corta o que deixou de valer.
func registerFolders(ctx context.Context, deps featureDeps) {
	service := folders.NewService(deps.db, deps.pairings)
	service.Require(deps.control.Sessions().Open)
	api.RegisterRoutes(deps.mux, deps.admin, service, deps.pairings, deps.audit)
	go service.RunLoop(ctx, 5*time.Second)
}
