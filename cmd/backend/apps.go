package main

import (
	"context"
	"database/sql"
	"net/http"

	"bindnet/backend/internal/apps"
	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/cert"
	"bindnet/backend/internal/nginxsites"
	"bindnet/backend/internal/workerapi"
)

// registerApps liga a integracao automatica de aplicacoes (Integracoes).
func registerApps(mux *http.ServeMux, admin *auth.Administrator, db *sql.DB, worker *workerapi.Client, sites *nginxsites.Manager,
	ensureCert func(name string, domains []string) error, caPEM string, aud *audit.Client) *apps.Service {
	applications := apps.NewService(apps.Options{
		DB: db, Worker: worker, Sites: sites, EnsureCert: ensureCert, CAPEM: caPEM,
		IssueToken: func(ctx context.Context, name string, backup bool) (string, string, error) {
			return cert.IssuePermanentIntegrationToken(ctx, db, name, backup)
		},
		Revoke: func(ctx context.Context, id string) error { return cert.RevokeIntegrationToken(ctx, db, id) },
	})
	apps.RegisterRoutes(mux, admin, applications, aud)
	return applications
}
