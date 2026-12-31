package sampling

import (
	"context"
	"database/sql"
	"time"

	"bindnet/backend/internal/hotspot/credit"
	"bindnet/backend/internal/hotspot/quota"
	"bindnet/backend/internal/hotspot/shaping"
	"bindnet/backend/internal/hotspot/speed"
	"bindnet/backend/internal/hotspot/store/credittrace"
	"bindnet/backend/internal/hotspot/store/dbtx"
	"bindnet/backend/internal/hotspot/store/limitstore"
	"bindnet/backend/internal/hotspot/store/profilestore"
	"bindnet/backend/internal/hotspot/store/sessionstore"
	"bindnet/backend/internal/hotspot/store/trafficstore"
	"bindnet/backend/internal/hotspot/timelimit"
	"bindnet/backend/internal/hotspot/usage"
	"bindnet/backend/internal/workerapi"
)

// reconcileGlobalUsage e o equivalente global de reconcileDeviceUsage -
// grava o delta acumulado (trafficstore.RecordGlobalUsage, tambem usado por
// globalQuotaExceeded via hotspot_global_traffic) e a amostra de
// velocidade geral (sob a chave sentinela speed.GlobalKey no
// mesmo speed.HistoryStore usado por dispositivo). Roda so aqui, a
// 1s - reconcileGlobal (reconcile/loop.go, 15s) so decide
// throttle/shaping a partir do acumulado ja atualizado por esta funcao,
// nunca grava o delta de novo (ver comentario la). A escrita vai para "tx" -
// a transacao unica do ciclo (ver sampleHotspotUsageOnce) - nunca para "db"
// direto, para nao confirmar sozinha fora do resto do ciclo.
func reconcileGlobalUsage(tx dbtx.Querier, worker *workerapi.Client, speedHistory *speed.HistoryStore) error {
	ctx := context.Background()
	download, upload, err := shaping.ReadStats(ctx, worker, "")
	if err != nil {
		return err
	}
	deltaDown, deltaUp, err := trafficstore.RecordGlobalUsage(tx, download, upload)
	if err != nil {
		return err
	}
	speedHistory.Record(speed.GlobalKey, deltaDown, deltaUp, time.Now())
	return nil
}

// reconcileDeviceUsage le os contadores acumulados do dispositivo,
// grava a amostra de velocidade deste ciclo e atualiza o acumulado de
// cota/credito - contraparte de reconcileDeviceShaping
// (reconcile/loop.go), que cuida so de shaping/bloqueio no ciclo de
// 15s. Reaplicar shaping aqui tambem seria redundante (shaping.EnsureDevice
// ja roda no ciclo de 15s) e caro demais pra rodar a cada segundo.
//
// As quatro primeiras escritas (velocidade, sessao, limites efetivos) entram
// na mesma "tx" do ciclo inteiro (ver sampleHotspotUsageOnce) - sao
// incondicionais, a cada dispositivo, a cada segundo, exatamente o que
// inundava a base de confirmacoes. quota/timelimit/credit ficam de fora de
// proposito: so escrevem quando um limite e cruzado (muito mais raras) e
// misturam chamada ao worker com escrita (credit.ledger.Debit grava tambem no
// Mongo) - juntar isso a uma transacao Postgres so, seria um risco bem maior
// que o ganho, por isso continuam em "db" direto, como antes.
func reconcileDeviceUsage(ctx context.Context, tx dbtx.Querier, db *sql.DB, worker *workerapi.Client, creditTrace *credittrace.Client, speedHistory *speed.HistoryStore, mac, ip string) error {
	download, upload, err := shaping.ReadStats(ctx, worker, mac)
	if err != nil {
		return err
	}
	deltaDown, deltaUp, err := trafficstore.RecordDeviceUsage(tx, mac, download, upload)
	if err != nil {
		return err
	}
	speedHistory.Record(mac, deltaDown, deltaUp, time.Now())
	usage.Daily.Add(mac, deltaDown, deltaUp)

	// Consumo da sessao e o trafego real do dispositivo, independente
	// do limitstore.LimitType (ver sessions/routes.go) - debitar credito ou
	// incrementar cota sao consequencias separadas, tratadas abaixo.
	if totalDelta := deltaDown + deltaUp; totalDelta != 0 {
		if err := sessionstore.IncrementConsumption(tx, mac, totalDelta); err != nil {
			return err
		}
	}

	limits, err := profilestore.EffectiveDeviceLimits(tx, mac)
	if err != nil {
		return err
	}

	if limits.LimitType == limitstore.LimitTypeQuota {
		if err := quota.ReconcileDevice(ctx, db, worker, mac, ip, limits, deltaDown, deltaUp); err != nil {
			return err
		}
	} else if err := quota.ClearStaleBlock(ctx, db, worker, mac, ip); err != nil {
		return err
	}

	if limits.LimitType == limitstore.LimitTypeTime {
		if err := timelimit.ReconcileDevice(ctx, db, worker, mac, ip); err != nil {
			return err
		}
	} else if err := timelimit.ClearStaleBlock(ctx, db, worker, mac, ip); err != nil {
		return err
	}

	return credit.ReconcileDevice(ctx, db, worker, creditTrace, mac, ip, limits.LimitType, deltaDown+deltaUp)
}
