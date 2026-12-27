package reconcile

import (
	"context"
	"database/sql"
	"log"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/hotspot/store/subscriptionstore"
)

// expireSubscriptions devolve ao perfil Padrao quem chegou ao fim do prazo.
func expireSubscriptions(ctx context.Context, db *sql.DB, audit *audit.Client) {
	ended, err := subscriptionstore.ExpireDue(ctx, db)
	if err != nil {
		log.Printf("[backend] reconciliacao: falha ao terminar subscricoes vencidas: %v", err)
	}
	for _, s := range ended {
		log.Printf("[backend] subscricao de %s no perfil %q terminou: volta ao perfil padrao", s.MAC, s.ProfileName)
		audit.Record(ctx, "subscription_expired", "sistema", subscriptionstore.AuditDetails(s, s.ExpiresAt))
	}
}
