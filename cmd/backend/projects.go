package main

import (
	"context"
	"time"

	"bindnet/backend/internal/projects"
)

// registerProjects liga «Publicar projeto»: usa o nginx, os certificados e a zona
// local que ja existem.
func registerProjects(ctx context.Context, deps featureDeps) {
	service := projects.NewService(projects.Options{
		DB: deps.db, Edge: deps.edge, Certs: deps.siteCerts, Zone: deps.projectZone,
		Record: func(event string, details map[string]any) { deps.audit.Record(ctx, event, "bindnet", details) },
	})
	deps.exposures.SetExclude(service.Domains)
	projects.RegisterRoutes(deps.mux, deps.admin, service, deps.audit)
	go service.Run(ctx, 15*time.Second)
}
