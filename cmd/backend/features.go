package main

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"bindnet/backend/internal/apps/copies"
	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/backup"
	"bindnet/backend/internal/blobstore"
	"bindnet/backend/internal/cert"
	"bindnet/backend/internal/dns"
	"bindnet/backend/internal/dnsfilter"
	"bindnet/backend/internal/dnslog"
	"bindnet/backend/internal/exposure"
	"bindnet/backend/internal/files"
	"bindnet/backend/internal/hotspot"
	"bindnet/backend/internal/hotspot/phone"
	"bindnet/backend/internal/httplog"
	"bindnet/backend/internal/integrationsites"
	"bindnet/backend/internal/mobileapp"
	"bindnet/backend/internal/mobileportal"
	"bindnet/backend/internal/monitor"
	"bindnet/backend/internal/netmap"
	"bindnet/backend/internal/nginxsites"
	"bindnet/backend/internal/notify"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/meet/phoneswitch"
	"bindnet/backend/internal/phonenotices"
	"bindnet/backend/internal/platform/config"
	"bindnet/backend/internal/platform/embedded"
	"bindnet/backend/internal/remotecontrol"
	"bindnet/backend/internal/remotecontrol/phonedevices"
	"bindnet/backend/internal/routerconn/panel"
	"bindnet/backend/internal/testboard"
	"bindnet/backend/internal/tracecopies"
	"bindnet/backend/internal/workerapi"
)

// featureDeps reune o que as funcionalidades de ferramentas do painel
// (inventario, monitor, backups...) precisam. Fica fora do
// main.go para o wiring principal nao crescer a cada funcionalidade nova.
type featureDeps struct {
	mux   *http.ServeMux
	admin *auth.Administrator
	db    *sql.DB
	// areas diz em que base vive cada area ja convertida (ver platform/embedded).
	areas  *embedded.Areas
	worker *workerapi.Client
	audit  *audit.Client
	caPEM  string
	// edge e o mesmo gestor do nginx da pagina Nginx (um so mutex).
	edge *nginxsites.Manager
	// siteCerts emite/renova os certificados dos sites das integracoes.
	siteCerts *cert.SiteCertificates
	// pairings: emparelhamentos entre Bindnets (troca de ficheiros com os pares).
	pairings *pairing.Service
	// control: sessoes de controle e o estado do agente deste computador.
	control *remotecontrol.Service
	// projectZone: zona local dos dominios dos projetos em desenvolvimento.
	projectZone func(context.Context) (string, error)
	exposures   *exposure.Service
	// copies: copias do Bindnet guardadas na aplicacao integrada.
	copies *copies.Client
}

func registerFeatures(deps featureDeps) {
	ctx := context.Background()
	registerSecondStep(deps)
	deps.pairings.SetLeafSigner(deps.siteCerts.SignLeaf)
	dnsfilter.RegisterRoutes(deps.mux, deps.admin, deps.db, deps.audit)
	dnslog.RegisterRoutes(deps.mux, deps.admin, deps.db, deps.audit)
	go dnslog.RunRollup(ctx, deps.db, time.Minute)
	hotspot.RegisterHotspotContentScheduleRoutes(deps.mux, deps.admin, deps.db, deps.worker, deps.audit)
	hotspot.RegisterHotspotDailyUsageRoutes(deps.mux, deps.admin, deps.db)
	go hotspot.StartDailyUsageFlushLoop(ctx, deps.db, time.Minute)
	registerVPN(ctx, deps)
	registerSNX(ctx, deps)
	panel.RegisterRoutes(deps.mux, deps.admin, deps.db, deps.audit)
	testboard.RegisterRoutes(deps.mux, deps.admin)
	control := deps.control
	remotecontrol.RegisterRoutes(deps.mux, deps.admin, control, deps.pairings, deps.audit)
	go control.RunLoop(ctx, 5*time.Second)
	phonedevices.RegisterRoutes(deps.mux, deps.admin, control.Devices(), deps.pairings, deps.audit)
	go control.Devices().RunLoop(ctx, 5*time.Second)
	go control.History().Run(ctx, 5*time.Second)
	go control.RunGateway(ctx, deps.pairings, 5*time.Second)
	go control.Displays().RunLoop(ctx, 5*time.Second)
	registerFolders(ctx, deps)
	noticeHint := phonenotices.Register(ctx, deps.mux, deps.admin, deps.pairings)
	mobileapp.RegisterRoutes(deps.mux, deps.admin, deps.pairings, config.Getenv("MOBILEAPP_DIR", "/usr/local/share/bindnet/mobileapp"))
	phone.RegisterRoutes(deps.mux, deps.admin, deps.pairings, deps.db, deps.worker, deps.audit)
	phoneswitch.RegisterRoutes(deps.mux, deps.admin, deps.pairings, deps.db, deps.audit)
	mobileportal.RegisterRoutes(deps.mux, deps.pairings, hotspot.NewPortal(deps.db, deps.worker, deps.audit))
	notify.RegisterRoutes(deps.mux, deps.admin, deps.db, deps.audit)
	registerPush(ctx, deps)
	monitor.RegisterRoutes(deps.mux, deps.admin, deps.db, deps.audit)
	go monitor.NewLoop(deps.db, monitor.NewChecker(deps.caPEM)).Run(ctx, 15*time.Second)

	blobs := blobstore.New(config.Getenv("BLOB_DIR", "/blobs"))
	fileService := files.NewService(deps.db, blobs)
	// Pasta do host das caixas de rececao (bind mount, ver docker-compose.services.yml).
	fileService.UseHostDir(files.HostDir{Root: config.Getenv("HOST_FILES_DIR", "/host-files"), Label: config.Getenv("BINDNET_HOST_FILES_DIR", "")})
	fileService.SetNotifier(func(kind, title, message, link string, external bool) {
		notify.Publish(context.Background(), deps.db, kind, title, message, link, external)
	})
	// Copia temporaria do que passa: desligada ate o dono a ligar no painel.
	temporary := tracecopies.New(deps.db, blobs)
	fileService.SetKeeper(temporary)
	tracecopies.RegisterRoutes(deps.mux, deps.admin, temporary, deps.audit)
	go temporary.Run(ctx)
	files.RegisterRoutes(deps.mux, deps.admin, fileService, deps.audit)
	go fileService.RunHostShares(ctx)
	peerFiles := files.NewPeers(fileService, deps.pairings)
	peerFiles.NoticeHint = noticeHint // a lista de ficheiros diz ao celular o que falta nos avisos
	peerFiles.RegisterPeerRoutes(deps.mux)
	go peerFiles.RunClipCleanup(ctx, time.Hour)
	peerFiles.RegisterPanelRoutes(deps.mux, deps.admin, deps.audit)
	netmap.RegisterRoutes(deps.mux, deps.admin, peerFiles, deps.db, deps.pairings, control.Status)

	backups := backup.NewService(deps.db, deps.areas, blobs)
	backups.UseRemote(deps.copies)
	backup.RegisterRoutes(deps.mux, deps.admin, backups, deps.audit)
	backups.Handover().RegisterIntegrationRoutes(deps.mux, cert.RequireIntegrationToken, deps.audit.Record)
	go backups.RunSchedule(ctx, 5*time.Minute)

	requestLog := httplog.NewService(dns.NginxConfigRoot(), deps.edge)
	httplog.RegisterRoutes(deps.mux, deps.admin, requestLog, deps.audit)
	go requestLog.RunSizeLimit(ctx, time.Minute)

	sites := integrationsites.NewService(deps.db, deps.edge, deps.siteCerts, dns.NginxConfigRoot())
	integrationsites.RegisterRoutes(deps.mux, sites, cert.RequireIntegrationToken, deps.audit)
	go sites.RenewLoop(ctx, 12*time.Hour)
	registerProjects(ctx, deps)
}
