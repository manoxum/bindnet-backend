package hotspot

import (
	"context"
	"database/sql"
	"log"
	"time"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/hotspot/content/blocklists"
	"bindnet/backend/internal/hotspot/lifecycle"
	"bindnet/backend/internal/hotspot/reconcile"
	"bindnet/backend/internal/hotspot/speed"
	"bindnet/backend/internal/hotspot/store/contentstore"
	"bindnet/backend/internal/hotspot/store/credittrace"
	"bindnet/backend/internal/hotspot/store/statefile"
	"bindnet/backend/internal/hotspot/usage"
	"bindnet/backend/internal/hotspot/usage/sampling"
	"bindnet/backend/internal/platform/config"
	"bindnet/backend/internal/platform/embedded"
	"bindnet/backend/internal/workerapi"
)

// LiveClient e um cliente do hotspot ligado agora (MAC normalizado + IP).
type LiveClient = reconcile.LiveClient

// RegisterReconcileHook regista uma funcao chamada em todo ciclo (15 s) com o
// hotspot no ar.
func RegisterReconcileHook(hook func(ctx context.Context, iface string, clients []LiveClient)) {
	reconcile.RegisterHook(hook)
}

// AutoStartHotspotOnBoot liga o hotspot no arranque, se o operador o pediu.
func AutoStartHotspotOnBoot(db *sql.DB, worker *workerapi.Client, audit *audit.Client) {
	lifecycle.AutoStartOnBoot(db, worker, audit)
}

// StartHotspotReconciliationLoop corre para sempre a reconciliacao.
func StartHotspotReconciliationLoop(db *sql.DB, worker *workerapi.Client, audit *audit.Client, interval time.Duration) {
	reconcile.StartLoop(db, worker, audit, interval)
}

// StartHotspotUsageSamplingLoop corre para sempre a amostragem de trafego.
func StartHotspotUsageSamplingLoop(db *sql.DB, worker *workerapi.Client, creditTrace *credittrace.Client, speedHistory *speed.HistoryStore, interval time.Duration) {
	sampling.StartLoop(db, worker, creditTrace, speedHistory, interval)
}

// StartDailyUsageFlushLoop grava periodicamente o consumo diario acumulado.
func StartDailyUsageFlushLoop(ctx context.Context, db *sql.DB, interval time.Duration) {
	usage.StartFlushLoop(ctx, db, interval)
}

// UseSharedFiles trata dos ficheiros que o backend entrega aos outros servicos:
// as listas de bloqueio (dns-provider) e a configuracao do hotspot.
func UseSharedFiles(db *sql.DB, areas *embedded.Areas) {
	UseBlocklistFiles(db, areas.Active())
	statefile.Use(context.Background(), areas.For("hotspot"), areas.For("dns"),
		config.Getenv("BINDNET_HOTSPOT_STATE_DIR", ""), areas.Active())
}

// UseBlocklistFiles poe as listas publicas em ficheiros (base embutida ligada) ou
// devolve-as a base. Chama-se antes do ciclo que as mantem.
func UseBlocklistFiles(db *sql.DB, on bool) {
	// So ha ficheiros numa pasta declarada, que o dns-provider tambem veja: sem
	// ela, ou sem a poder usar, as listas ficam na base e o arranque segue.
	dir := config.Getenv("BINDNET_BLOCKLIST_DIR", "")
	if dir == "" {
		if on {
			log.Println("[backend] sem BINDNET_BLOCKLIST_DIR: as listas de bloqueio ficam na base")
		}
		return
	}
	if err := contentstore.UseDomainFiles(db, dir, on); err != nil {
		log.Printf("[backend] aviso: ficheiros de bloqueio em %s: %v; as listas ficam na base", dir, err)
	}
}

// StartContentBlocklistSyncLoop mantem as listas de conteudo em uso.
func StartContentBlocklistSyncLoop(db *sql.DB) {
	blocklists.StartSyncLoop(db)
}
