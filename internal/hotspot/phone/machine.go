package phone

import (
	"context"
	"database/sql"
	"net/http"

	"bindnet/backend/internal/hotspot/devices"
	"bindnet/backend/internal/hotspot/lifecycle"
	"bindnet/backend/internal/hotspot/panel"
	"bindnet/backend/internal/hotspot/store/settings"
	"bindnet/backend/internal/workerapi"
)

// machine e o que as rotas do celular pedem a este computador; nos ensaios e a fingir, para
// nunca mexerem no hotspot verdadeiro.
type machine interface {
	Allowed(ctx context.Context, id string) (bool, error)
	Status(ctx context.Context) (map[string]any, error)
	Config(ctx context.Context) (map[string]string, error)
	Devices(r *http.Request) ([]device, error)
	Start() (int, error)
	Stop() ([]string, error)
	Save(ctx context.Context, values map[string]string) error
	Apply() error
}

type local struct {
	db     *sql.DB
	worker *workerapi.Client
}

func (l local) Allowed(ctx context.Context, id string) (bool, error) { return loadGrant(ctx, l.db, id) }

func (l local) Status(ctx context.Context) (map[string]any, error) {
	return panel.CurrentStatus(ctx, l.worker)
}

func (l local) Config(ctx context.Context) (map[string]string, error) { return settings.Get(ctx, l.db) }

func (l local) Devices(r *http.Request) ([]device, error) {
	clients, err := devices.ListEnriched(r, l.db, l.worker)
	if err != nil {
		return nil, err
	}
	list := make([]device, 0, len(clients))
	for _, c := range clients {
		list = append(list, device{Name: firstName(c.Alias, c.DeviceName, c.Hostname, c.Vendor, c.MAC), IP: c.IP, Blocked: c.Blocked})
	}
	return list, nil
}

func (l local) Start() (int, error)     { return lifecycle.Start(l.db, l.worker) }
func (l local) Stop() ([]string, error) { return lifecycle.Stop(l.db, l.worker) }
func (l local) Apply() error            { return lifecycle.Apply(l.db, l.worker) }

func (l local) Save(ctx context.Context, values map[string]string) error {
	return settings.Save(ctx, l.db, values)
}

func firstName(names ...string) string {
	for _, name := range names {
		if name != "" {
			return name
		}
	}
	return ""
}
