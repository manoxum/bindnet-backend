package tracecapture

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"fmt"
	"log"
	"time"

	"bindnet/backend/internal/trace"
)

const (
	watchEvery = 10 * time.Second
	// lookBack cobre um reinicio; o mesmo ID duas vezes nao duplica.
	lookBack = time.Hour
)

// fixedID e sempre o mesmo para o mesmo acontecimento.
func fixedID(parts ...any) string {
	h := sha256.Sum256([]byte(fmt.Sprint(parts...)))
	h[6], h[8] = h[6]&0x0f|0x50, h[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// Watch regista o que nao passa por pedidos: aparelhos que entram e saem do
// hotspot e copias de seguranca que sairam.
func (c *Collector) Watch(ctx context.Context, db *sql.DB) {
	seen := map[string]time.Time{}
	once := func(e trace.Event) {
		if _, ok := seen[e.ID]; !ok {
			seen[e.ID] = time.Now()
			c.Add(e)
		}
	}
	for {
		since := time.Now().Add(-lookBack)
		if err := sessions(ctx, db, since, once); err != nil && ctx.Err() == nil {
			log.Printf("[backend] rasto: aparelhos do hotspot: %v", err)
		}
		if err := copies(ctx, db, since, once); err != nil && ctx.Err() == nil {
			log.Printf("[backend] rasto: copias de seguranca: %v", err)
		}
		// Passado o dobro da janela ja nada disto volta a ser lido.
		for id, at := range seen {
			if time.Since(at) > 2*lookBack {
				delete(seen, id)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(watchEvery):
		}
	}
}

func sessions(ctx context.Context, db *sql.DB, since time.Time, add func(trace.Event)) error {
	rows, err := db.QueryContext(ctx, `SELECT s.id, s.mac_address, s.started_at, s.ended_at, s.total_bytes,
		COALESCE(i.alias, i.device_name, ''), COALESCE(i.os_name, '') FROM hotspot_device_sessions s
		LEFT JOIN hotspot_device_info i ON i.mac_address = s.mac_address
		WHERE s.started_at > $1 OR s.ended_at > $1 ORDER BY s.id`, since)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, total int64
		var mac, name, system string
		var started time.Time
		var ended sql.NullTime
		if err := rows.Scan(&id, &mac, &started, &ended, &total, &name, &system); err != nil {
			return err
		}
		e := trace.Event{ID: fixedID("hotspot-in", id, started.UnixMicro()), At: started, Channel: "hotspot", Action: "connected",
			Direction: trace.In, Result: "ok", Object: mac, MAC: mac, DeviceName: name, OS: system, Medium: "hotspot"}
		add(e)
		if ended.Valid {
			e.ID, e.At, e.Action = fixedID("hotspot-out", id, started.UnixMicro()), ended.Time, "disconnected"
			e.Moved, e.Size = total, total
			add(e)
		}
	}
	return rows.Err()
}

func copies(ctx context.Context, db *sql.DB, since time.Time, add func(trace.Event)) error {
	rows, err := db.QueryContext(ctx, `SELECT finished_at, error, size_bytes FROM backup_results WHERE finished_at > $1`, since)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var at time.Time
		var reason string
		var size int64
		if err := rows.Scan(&at, &reason, &size); err != nil {
			return err
		}
		e := trace.Event{ID: fixedID("backup", at.UnixMicro()), At: at, Channel: "backup", Action: "backup_run", Direction: trace.Out,
			Result: "ok", Size: size, Moved: size}
		if reason != "" {
			e.Result, e.Reason, e.Moved = "failed", reason, 0
		}
		add(e)
	}
	return rows.Err()
}
