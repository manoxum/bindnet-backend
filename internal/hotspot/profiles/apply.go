package profiles

import (
	"context"
	"database/sql"
	"log"

	"bindnet/backend/internal/hotspot/connected"
	"bindnet/backend/internal/hotspot/credit"
	"bindnet/backend/internal/hotspot/isolation"
	"bindnet/backend/internal/hotspot/shaping"
	"bindnet/backend/internal/hotspot/store/profilestore"
	"bindnet/backend/internal/hotspot/store/settings"
	"bindnet/backend/internal/hotspot/timelimit"
	"bindnet/backend/internal/workerapi"
)

// applyProfileShapingLive reaplica ao vivo o shaping de todo
// dispositivo conectado agora que esta vinculado a este perfil -
// chamado depois de editar um perfil, mesmo espirito de
// applyGlobalShapingLive/shaping.ApplyDeviceLive. Nao pula mais quem tem
// override proprio em hotspot_device_limits: desde que o perfil decida
// o limite inteiro a menos que seja "custom" (ver profilestore.EffectiveDeviceLimits),
// um override deixado de uma configuracao antiga so importa se o
// perfil (recem-editado) for "custom" - shaping.EnsureDevice ja resolve
// isso sozinho a cada chamada, entao reaplicar em todo mundo e sempre
// seguro/correto.
func applyProfileShapingLive(ctx context.Context, db *sql.DB, worker *workerapi.Client, profileID string) {
	iface, err := settings.WifiInterface(ctx, db)
	if err != nil {
		return
	}
	clients, err := connected.List(ctx, worker, iface)
	if err != nil {
		return
	}
	for _, client := range clients {
		id, err := profilestore.DeviceProfileID(db, client.MAC)
		if err != nil || id != profileID {
			continue
		}
		_ = shaping.EnsureDevice(ctx, db, worker, iface, client.MAC, client.IP)
		_, _ = credit.SyncFromProfile(ctx, db, worker, client.MAC)
		_, _ = timelimit.SyncFromProfile(ctx, db, worker, client.MAC)
	}
}

// ApplyDeviceLive poe em vigor o perfil que um dispositivo acabou de receber
// (pelo admin ou por um voucher). E so para nao esperar: o que falhar aqui (ex.:
// worker inacessivel) e refeito no proximo ciclo da reconciliacao.
func ApplyDeviceLive(ctx context.Context, db *sql.DB, worker *workerapi.Client, mac string) {
	shaping.ApplyDeviceLive(ctx, db, worker, mac)
	// As regras de isolamento por perfil passam ou deixam de valer para ele.
	isolation.ApplyLive(ctx, db, worker)
	if _, err := credit.SyncFromProfile(ctx, db, worker, mac); err != nil {
		log.Printf("[backend] perfil do dispositivo %s persistido, mas sincronizacao de credito falhou: %v", mac, err)
	}
	if _, err := timelimit.SyncFromProfile(ctx, db, worker, mac); err != nil {
		log.Printf("[backend] perfil do dispositivo %s persistido, mas sincronizacao de tempo falhou: %v", mac, err)
	}
}
