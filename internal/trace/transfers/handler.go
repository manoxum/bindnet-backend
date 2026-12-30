// Package transfers acrescenta ao rasto o que o programa do computador enviou e recebeu.
package transfers

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/platform/requestip"
	"bindnet/backend/internal/trace"
)

// transfer e o que o programa do computador conta de um envio ou rececao de
// ficheiros. So nomes e medidas: o conteudo nunca passa por aqui.
type transfer struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	Sent       bool      `json:"sent"`
	Object     string    `json:"object"`
	Items      int       `json:"items"`
	Size       int64     `json:"sizeBytes"`
	Moved      int64     `json:"movedBytes"`
	Result     string    `json:"result"`
	Reason     string    `json:"reason"`
	DeviceName string    `json:"deviceName"`
	Medium     string    `json:"medium"`
}

// event fixa aqui o que quem chama nao escolhe: o canal, o sentido e a origem.
func (t transfer) event() trace.Event {
	action, direction := "received", trace.In
	if t.Sent {
		action, direction = "sent", trace.Out
	}
	return trace.Event{ID: t.ID, At: t.At, Source: "desktop", Channel: "files", Action: action, Direction: direction, Object: t.Object,
		Items: t.Items, Size: t.Size, Moved: t.Moved, Result: t.Result, Reason: t.Reason, DeviceName: t.DeviceName, Medium: t.Medium}
}

// Handler acrescenta ao rasto, so com a sessao do painel; a lista le-se por GET /api/trace?channel=files.
func Handler(admin *auth.Administrator, l *trace.Ledger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body transfer
		if json.NewDecoder(io.LimitReader(r.Body, 8<<10)).Decode(&body) != nil {
			http.Error(w, "pedido invalido", http.StatusBadRequest)
			return
		}
		event := body.event()
		event.Actor, _ = auth.SessionUser(r, admin)
		event.IP = requestip.ClientIP(r)
		if err := l.Record(r.Context(), event); err != nil {
			log.Printf("[backend] rasto: %v", err)
			http.Error(w, "nao foi possivel registar", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
}
