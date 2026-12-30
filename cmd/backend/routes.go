package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/dns"
	"bindnet/backend/internal/hotspot"
	"bindnet/backend/internal/hotspot/store"
	"bindnet/backend/internal/platform/config"
	"bindnet/backend/internal/trace"
	"bindnet/backend/internal/trace/transfers"
	"bindnet/backend/internal/tracecapture"
	"bindnet/backend/internal/workerapi"
)

// registerHotspot regista as rotas do hotspot (fora do main.go para o wiring
// principal nao crescer).
func registerHotspot(mux *http.ServeMux, admin *auth.Administrator, database *sql.DB, worker *workerapi.Client,
	auditClient *audit.Client, creditTrace *store.CreditTraceClient, speedHistory *hotspot.DeviceSpeedHistoryStore) {
	hotspot.RegisterHotspotRoutes(mux, worker, admin, auditClient, database)
	hotspot.RegisterHotspotDeviceRoutes(mux, admin, database, worker)
	hotspot.RegisterHotspotDeviceHistoryRoutes(mux, admin, database, worker)
	hotspot.RegisterHotspotBlocklistRoutes(mux, admin, database, worker)
	hotspot.RegisterHotspotDeviceLimitRoutes(mux, admin, database, worker)
	hotspot.RegisterHotspotDeviceQuotaRoutes(mux, admin, database, worker, auditClient)
	hotspot.RegisterHotspotDeviceSpeedHistoryRoutes(mux, admin, speedHistory)
	hotspot.RegisterHotspotCreditRoutes(mux, admin, database, worker, auditClient)
	hotspot.RegisterHotspotCreditHistoryRoutes(mux, admin, database)
	hotspot.RegisterHotspotTimeRoutes(mux, admin, database, worker, auditClient)
	hotspot.RegisterHotspotContentRoutes(mux, admin, database, worker, auditClient)
	hotspot.RegisterHotspotContentCategoryRoutes(mux, admin, database)
	hotspot.RegisterHotspotContentLinkRoutes(mux, admin, database, worker)
	hotspot.RegisterHotspotSessionRoutes(mux, admin, database, creditTrace)
	hotspot.RegisterHotspotStatsRoutes(mux, admin, database, worker)
	hotspot.RegisterHotspotProfileRoutes(mux, admin, database, worker, auditClient)
	hotspot.RegisterHotspotIsolationRoutes(mux, admin, database, worker, auditClient)
	hotspot.RegisterHotspotFirewallRoutes(mux, admin, database, worker, auditClient)
	hotspot.RegisterHotspotVoucherRoutes(mux, admin, database, auditClient)
	hotspot.RegisterHotspotMessageRoutes(mux, admin, database, worker, auditClient)
	hotspot.RegisterHotspotPortalRoutes(mux, database, worker, auditClient)
}

// registerDNS regista as rotas do DNS.
func registerDNS(mux *http.ServeMux, admin *auth.Administrator, database *sql.DB, worker *workerapi.Client, auditClient *audit.Client) {
	dns.RegisterDNSRoutes(mux, worker, admin, auditClient, database)
	dns.RegisterDNSRouteRoutes(mux, admin, database, auditClient)
	dns.RegisterDNSPeerRoutes(mux, admin, database, worker, auditClient)
	dns.RegisterDNSRecordRoutes(mux, admin, database, auditClient)
	dns.RegisterLocalTLDRoutes(mux, admin, database, auditClient)
}

// registerTrace regista o rasto auditavel, liga-lhe a auditoria e o que entra
// sem pedido, e devolve o que poe o registo a frente do backend.
func registerTrace(mux *http.ServeMux, admin *auth.Administrator, database *sql.DB, worker *workerapi.Client,
	auditClient *audit.Client) func(http.Handler) http.Handler {
	ctx := context.Background()
	ledger := trace.New(database)
	trace.RegisterRoutes(mux, admin, ledger, auditClient)
	mux.HandleFunc("POST /api/trace/transfers", auth.RequireSession(admin, transfers.Handler(admin, ledger)))
	go ledger.Run(ctx)
	collector := tracecapture.New(ledger, tracecapture.NewDirectory(database, worker).Enrich)
	auditClient.Observe(collector.Audit)
	trace.SetSink(collector.Report)
	go collector.Run(ctx)
	go collector.Watch(ctx, database)
	user := func(r *http.Request) string {
		name, _ := auth.SessionUser(r, admin)
		return name
	}
	return func(next http.Handler) http.Handler { return collector.Wrap(mux, user, next) }
}

func serve(handler http.Handler) {
	port := config.Getenv("BACKEND_PORT", "8090")
	log.Println("[backend] ouvindo em :" + port)
	if err := http.ListenAndServe(config.Getenv("BACKEND_LISTEN", "")+":"+port, handler); err != nil {
		log.Fatalf("[backend] erro no servidor: %v", err)
	}
}
