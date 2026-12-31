package main

import (
	"context"
	"net/http"
	"time"

	"bindnet/backend/internal/hotspot"
	"bindnet/backend/internal/mobilevpn"
	"bindnet/backend/internal/platform/config"
	"bindnet/backend/internal/snx"
	"bindnet/backend/internal/vpn"
	"bindnet/backend/internal/vpn/ondemand"
)

// registerVPN liga o painel ao vpn-egress e a politica por dispositivo ao ciclo
// de reconciliacao do hotspot. VPN_EGRESS_IP tem de bater com o ipv4_address do
// servico no compose: e o proximo salto dos clientes com VPN.
func registerVPN(ctx context.Context, deps featureDeps) {
	egress := onDemandVPN(ctx, deps, "vpn-egress",
		config.Getenv("VPN_EGRESS_ORIGIN", "http://vpn-egress:4575"), nil)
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
	service := onDemandVPN(ctx, deps, "vpn-snx",
		config.Getenv("VPN_SNX_ORIGIN", "http://vpn-snx:4576"), snxBusy)
	// O ciclo de fundo so pergunta: quem arranca o servico e o painel.
	steerer := snx.NewSteerer(snx.Store(deps.areas.For("snx")), service.Passive(), deps.worker, config.Getenv("VPN_SNX_IP", "10.91.0.31"))
	snx.RegisterRoutes(deps.mux, deps.admin, deps.areas.For("snx"), service, steerer, deps.audit)
	hotspot.RegisterReconcileHook(func(_ context.Context, iface string, clients []hotspot.LiveClient) {
		live := make([]snx.Client, len(clients))
		for i, c := range clients {
			live[i] = snx.Client{MAC: c.MAC, IP: c.IP}
		}
		steerer.Live(iface, live)
	})
	go steerer.Run(ctx, 10*time.Second)
}

// vpnIdle e o tempo sem pedidos ao fim do qual o contentor da VPN e parado.
const vpnIdle = 10 * time.Minute

// onDemandVPN liga o contentor so quando ha um pedido e para-o sem uso. Sem
// token o servico fica inativo por desenho, e nao ha nada a arrancar.
func onDemandVPN(ctx context.Context, deps featureDeps, name, origin string, busy func(*vpn.Egress) func(context.Context) bool) *vpn.Egress {
	client := vpn.NewEgress(origin, config.Getenv("VPN_EGRESS_TOKEN", ""))
	if config.Getenv("VPN_EGRESS_TOKEN", "") == "" {
		return client
	}
	service := &ondemand.Service{Name: name, Worker: deps.worker, Idle: vpnIdle, Healthy: client.Healthy}
	if busy != nil {
		service.Busy = busy(client)
	}
	go service.Run(ctx, time.Minute)
	return client.OnDemand(service)
}

// snxBusy: so se para o vpn-snx sem gateway ou desligado pela pessoa. Ligado, a
// tentar, a espera do certificado ou falhado fica de pe: um arranque novo
// repetiria o inicio de sessao e podia bloquear a conta.
func snxBusy(client *vpn.Egress) func(context.Context) bool {
	return func(ctx context.Context) bool {
		var status struct {
			State string `json:"state"`
		}
		if err := client.Call(ctx, http.MethodGet, "/snx", nil, &status); err != nil {
			return true
		}
		return status.State != "off" && status.State != "unset"
	}
}
