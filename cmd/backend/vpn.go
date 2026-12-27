package main

import (
	"context"
	"database/sql"
	"time"

	"bindnet/backend/internal/hotspot"
	"bindnet/backend/internal/mobilevpn"
	"bindnet/backend/internal/platform/config"
	"bindnet/backend/internal/snx"
	"bindnet/backend/internal/vpn"
)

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
func registerSNX(ctx context.Context, deps featureDeps, store *sql.DB) {
	service := vpn.NewEgress(
		config.Getenv("VPN_SNX_ORIGIN", "http://vpn-snx:4576"),
		config.Getenv("VPN_EGRESS_TOKEN", ""),
	)
	steerer := snx.NewSteerer(snx.Store(store), service, deps.worker, config.Getenv("VPN_SNX_IP", "10.91.0.31"))
	snx.RegisterRoutes(deps.mux, deps.admin, store, service, steerer, deps.audit)
	hotspot.RegisterReconcileHook(func(_ context.Context, iface string, clients []hotspot.LiveClient) {
		live := make([]snx.Client, len(clients))
		for i, c := range clients {
			live[i] = snx.Client{MAC: c.MAC, IP: c.IP}
		}
		steerer.Live(iface, live)
	})
	go steerer.Run(ctx, 10*time.Second)
}
