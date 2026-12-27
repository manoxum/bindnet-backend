package main

import (
	"context"
	"database/sql"
	"net/http"
	"time"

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
	"bindnet/backend/internal/httplog"
	"bindnet/backend/internal/integrationsites"
	"bindnet/backend/internal/mobileapp"
	"bindnet/backend/internal/mobileportal"
	"bindnet/backend/internal/mobilevpn"
	"bindnet/backend/internal/monitor"
	"bindnet/backend/internal/nginxsites"
	"bindnet/backend/internal/notify"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/phonenotices"
	"bindnet/backend/internal/platform/config"
	"bindnet/backend/internal/remotecontrol"
	"bindnet/backend/internal/remotecontrol/phonedevices"
	"bindnet/backend/internal/snx"
	"bindnet/backend/internal/vpn"
	"bindnet/backend/internal/workerapi"
)

// featureDeps reune o que as funcionalidades de ferramentas do painel
// (inventario, monitor, backups...) precisam. Fica fora do
// main.go para o wiring principal nao crescer a cada funcionalidade nova.
type featureDeps struct {
	mux    *http.ServeMux
	admin  *auth.Administrator
	db     *sql.DB
	worker *workerapi.Client
	audit  *audit.Client
	caPEM  string
	// edge e o mesmo gestor do nginx da pagina Nginx (um so mutex).
	edge *nginxsites.Manager
	// siteCerts emite/renova os certificados dos sites das integracoes.
	siteCerts *cert.SiteCertificates
	// pairings: emparelhamentos entre Bindnets (troca de ficheiros com os pares).
	pairings *pairing.Service
	// projectZone: zona local dos dominios dos projetos em desenvolvimento.
	projectZone func(context.Context) (string, error)
	exposures   *exposure.Service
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
	registerVPN(deps)
	registerSNX(ctx, deps)
	control := remotecontrol.NewService(deps.db, deps.pairings)
	remotecontrol.RegisterRoutes(deps.mux, deps.admin, control, deps.pairings, deps.audit)
	go control.RunLoop(ctx, 5*time.Second)
	phonedevices.RegisterRoutes(deps.mux, deps.admin, control.Devices(), deps.pairings, deps.audit)
	go control.Devices().RunLoop(ctx, 5*time.Second)
	go control.History().Run(ctx, 5*time.Second)
	go control.RunGateway(ctx, deps.pairings, 5*time.Second)
	go control.Displays().RunLoop(ctx, 5*time.Second)
	noticeHint := phonenotices.Register(ctx, deps.mux, deps.admin, deps.pairings)
	mobileapp.RegisterRoutes(deps.mux, deps.admin, deps.pairings, "/usr/local/share/bindnet/mobileapp")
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
	files.RegisterRoutes(deps.mux, deps.admin, fileService, deps.audit)
	peerFiles := files.NewPeers(fileService, deps.pairings)
	peerFiles.NoticeHint = noticeHint // a lista de ficheiros diz ao celular o que falta nos avisos
	peerFiles.RegisterPeerRoutes(deps.mux)
	go peerFiles.RunClipCleanup(ctx, time.Hour)
	peerFiles.RegisterPanelRoutes(deps.mux, deps.admin, deps.audit)

	backups := backup.NewService(deps.db, blobs)
	backup.RegisterRoutes(deps.mux, deps.admin, backups, deps.audit)
	go backups.RunSchedule(ctx, 5*time.Minute)

	requestLog := httplog.NewService(dns.NginxConfigRoot(), deps.edge)
	httplog.RegisterRoutes(deps.mux, deps.admin, requestLog, deps.audit)
	go requestLog.RunSizeLimit(ctx, time.Minute)

	sites := integrationsites.NewService(deps.db, deps.edge, deps.siteCerts, dns.NginxConfigRoot())
	integrationsites.RegisterRoutes(deps.mux, sites, cert.RequireIntegrationToken, deps.audit)
	go sites.RenewLoop(ctx, 12*time.Hour)
	registerProjects(ctx, deps)
}

// registerVPN liga o painel ao vpn-egress e a politica por dispositivo ao ciclo
// de reconciliacao do hotspot. VPN_EGRESS_IP tem de bater com o ipv4_address do
// servico no compose: e o proximo salto dos clientes com VPN.
func registerVPN(deps featureDeps) {
	egress := vpn.NewEgress(
		config.Getenv("VPN_EGRESS_ORIGIN", "http://vpn-egress:4575"),
		config.Getenv("VPN_EGRESS_TOKEN", ""),
	)
	steerer := vpn.NewSteerer(deps.db, egress, deps.worker, config.Getenv("VPN_EGRESS_IP", "10.91.0.30"))
	vpn.RegisterRoutes(deps.mux, deps.admin, deps.db, egress, steerer, deps.audit)
	mobilevpn.RegisterRoutes(deps.mux, deps.admin, mobilevpn.NewService(deps.db, deps.pairings, egress), deps.audit)
	hotspot.RegisterReconcileHook(func(ctx context.Context, iface string, clients []hotspot.LiveClient) {
		live := make([]vpn.LiveClient, len(clients))
		for i, c := range clients {
			live[i] = vpn.LiveClient{MAC: c.MAC, IP: c.IP}
		}
		steerer.Reconcile(ctx, iface, live)
	})
}

// registerSNX liga o painel ao vpn-snx (rede interna por Check Point). Tem ciclo
// proprio porque o acesso deste computador nao depende do hotspot; do gancho vem
// so quem esta ligado. VPN_SNX_IP tem de bater com o ipv4_address no compose.
func registerSNX(ctx context.Context, deps featureDeps) {
	service := vpn.NewEgress(
		config.Getenv("VPN_SNX_ORIGIN", "http://vpn-snx:4576"),
		config.Getenv("VPN_EGRESS_TOKEN", ""),
	)
	steerer := snx.NewSteerer(snx.Store(deps.db), service, deps.worker, config.Getenv("VPN_SNX_IP", "10.91.0.31"))
	snx.RegisterRoutes(deps.mux, deps.admin, deps.db, service, steerer, deps.audit)
	hotspot.RegisterReconcileHook(func(_ context.Context, iface string, clients []hotspot.LiveClient) {
		live := make([]snx.Client, len(clients))
		for i, c := range clients {
			live[i] = snx.Client{MAC: c.MAC, IP: c.IP}
		}
		steerer.Live(iface, live)
	})
	go steerer.Run(ctx, 10*time.Second)
}
