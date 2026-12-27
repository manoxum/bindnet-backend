package credittrace

import (
	"log"
	"time"

	"github.com/ostafen/clover"
)

// purgeBatch cabe numa transacao da CloverDB afinada (ver leanclover); um
// dispositivo gera dezenas de milhares de linhas entre duas limpezas.
const purgeBatch = 5000

// purgeExpired apaga os debitos mais antigos que a retencao configurada
// (HOTSPOT_CREDIT_TRACE_RETENTION_DAYS), ja que a CloverDB nao expira sozinha.
func (c *Client) purgeExpired() {
	limit := time.Now().Add(-creditTraceRetention()).UnixMilli()
	expired := c.db.Query(creditTraceCollection).Where(clover.Field("createdAt").Lt(limit))
	for {
		found, err := expired.Limit(1).FindAll()
		if err == nil && len(found) == 0 {
			return
		}
		if err == nil {
			err = expired.Limit(purgeBatch).Delete()
		}
		if err != nil {
			log.Printf("[backend] erro ao limpar trace de credito expirado: %v", err)
			return
		}
	}
}
