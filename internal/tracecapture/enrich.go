package tracecapture

import (
	"context"
	"database/sql"
	"sync"
	"time"

	"bindnet/backend/internal/hotspot/connected"
	"bindnet/backend/internal/trace"
	"bindnet/backend/internal/workerapi"
)

const liveFor = 10 * time.Second

// Directory da nomes e MAC ao que so tem IP ou emparelhamento. So e chamado
// pela goroutine que grava, nunca por quem atende um pedido.
type Directory struct {
	db     *sql.DB
	worker *workerapi.Client
	mu     sync.Mutex
	at     time.Time
	live   map[string]connected.Client
}

func NewDirectory(db *sql.DB, worker *workerapi.Client) *Directory {
	return &Directory{db: db, worker: worker}
}

// client procura entre os aparelhos ligados agora ao hotspot, por IP ou MAC.
func (d *Directory) client(ctx context.Context, ip, mac string) (connected.Client, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if time.Since(d.at) > liveFor {
		d.at, d.live = time.Now(), map[string]connected.Client{}
		ctx, stop := context.WithTimeout(ctx, 2*time.Second)
		defer stop()
		if iface, err := connected.WifiInterface(ctx, d.db); err == nil {
			list, err := connected.List(ctx, d.worker, iface)
			for _, one := range list {
				if err == nil {
					d.live[one.IP], d.live[one.MAC] = one, one
				}
			}
		}
	}
	key := ip
	if key == "" {
		key = mac
	}
	found, ok := d.live[key]
	return found, ok
}

// Enrich completa o que faltar; o que nao se sabe fica vazio.
func (d *Directory) Enrich(ctx context.Context, e *trace.Event) {
	if e.PairingID != "" && e.DeviceName == "" {
		_ = d.db.QueryRowContext(ctx, `SELECT peer_name FROM mesh_pairings WHERE id::text = lower($1)`, e.PairingID).Scan(&e.DeviceName)
	}
	// Na rede do hotspot o IP da o MAC, e o MAC da o IP.
	if (e.IP == "") != (e.MAC == "") {
		if found, ok := d.client(ctx, e.IP, e.MAC); ok {
			e.IP, e.MAC = found.IP, found.MAC
			if e.DeviceName == "" {
				e.DeviceName = found.Hostname
			}
		}
	}
}
