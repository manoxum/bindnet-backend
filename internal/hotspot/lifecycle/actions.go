package lifecycle

import (
	"database/sql"
	"fmt"
	"net/http"

	"bindnet/backend/internal/hotspot/connected"
	"bindnet/backend/internal/hotspot/store/settings"
	"bindnet/backend/internal/workerapi"
)

// Ligar, parar e reaplicar, partilhados pelo painel (routes.go) e pelo celular (../phone). O
// numero devolvido com um erro e o estado HTTP a responder. Cada um corre no seu proprio
// contexto (context.go): estas acoes derrubam a rede de quem as pediu.

func Start(db *sql.DB, worker *workerapi.Client) (int, error) {
	ctx, cancel := detachedHotspotContext()
	defer cancel()

	iface, err := connected.WifiInterface(ctx, db)
	if err != nil {
		return http.StatusBadRequest, err
	}
	// O worker desgerencia a placa fisica no NetworkManager (quando
	// nao ha STA associada) internamente, bem em cima do "docker exec
	// ... start" - ver unmanageWifiInterfaceIfIdle em
	// services/bindnet-worker/controller/internal/hotspot/service.go. Fazer
	// essa checagem aqui tambem, bem mais cedo, so alargava a janela
	// entre a checagem e a tentativa real do create_ap (o hotspot
	// ainda leva alguns segundos pra rodar de fato:
	// EnsureHotspotContainer, restart do dns-provider, espera do
	// banco), dando tempo de sobra pra uma associacao Wi-Fi marginal
	// cair entre as duas. O container do hotspot fica vivo;
	// ligar/desligar controla apenas o servico AP interno.
	//
	// Intencao ANTES da acao, mesmo motivo do Stop abaixo: se o
	// pedido morrer no meio, o loop de reconciliacao
	// (recoverHotspotIfDesired) e quem termina o servico - mas so se
	// a intencao ja estiver gravada.
	if err := settings.SetDesiredState(ctx, db, true); err != nil {
		return http.StatusInternalServerError, fmt.Errorf("falha ao gravar a intencao de ligar o hotspot: %w", err)
	}
	if err := startHotspotRuntimeConfig(ctx, db, worker.Slow(), StartReasonManual); err != nil {
		return http.StatusBadGateway, err
	}
	reapplyHotspotRules(ctx, db, worker, iface)
	return 0, nil
}

// Stop devolve em problems o que falhou depois de a intencao de parar ja estar gravada.
func Stop(db *sql.DB, worker *workerapi.Client) (problems []string, err error) {
	ctx, cancel := detachedHotspotContext()
	defer cancel()

	// Erro aqui nao aborta: sem WIFI_INTERFACE ainda queremos parar o
	// servico, so nao ha placa nomeada pra devolver ao NetworkManager
	// (stopHotspotAndTeardown trata iface vazia).
	iface, _ := connected.WifiInterface(ctx, db)

	// INTENCAO PRIMEIRO, antes de qualquer chamada ao worker. O
	// hotspot volta sozinho em ate 15s se esta gravacao nao
	// acontecer: recoverHotspotIfDesired (reconcile/loop.go) ve o
	// AP parado com _DESIRED_STATE ainda em "running" e religa. Era
	// exatamente esse o sintoma "parei e ele voltou" - o handler
	// antigo gravava a intencao no FIM, depois de um teardown que
	// abortava por timeout antes de chegar la.
	if err := settings.SetDesiredState(ctx, db, false); err != nil {
		return nil, fmt.Errorf("falha ao gravar a intencao de parar o hotspot: %w", err)
	}
	return stopHotspotAndTeardown(ctx, worker, iface), nil
}

// Apply reinicia a rede com a configuracao gravada.
func Apply(db *sql.DB, worker *workerapi.Client) error {
	ctx, cancel := detachedHotspotContext()
	defer cancel()
	if err := ApplyRuntimeConfig(ctx, db, worker.Slow(), StartReasonManual); err != nil {
		return err
	}
	if iface, err := connected.WifiInterface(ctx, db); err == nil {
		reapplyHotspotRules(ctx, db, worker, iface)
	}
	return nil
}
