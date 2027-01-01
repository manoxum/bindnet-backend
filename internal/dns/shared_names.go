package dns

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"bindnet/backend/internal/platform/domain"
)

const (
	// KeySharedNames leva ao worker os nomes *.local.com de outros nos que abrem aqui.
	KeySharedNames = "SHARED_NAMES"
	// TunnelSitePrefix comeca o nome do site de cada tunel (bindnet-tunnel-<nome>).
	TunnelSitePrefix = "bindnet-tunnel-"
	// maxSharedNames e o mesmo limite do Windows (winserver/names).
	maxSharedNames = 100
)

// HostRoutes junta a config os nomes de outros nos abaixo de domain.Shared. Quem nao tem esse dominio como
// seu precisa de os encaminhar um a um para o dns-provider: local.com e um dominio da Internet.
// Saem da pasta do nginx, que ja esta certa quando se ativa; mesh_tunnels so se escreve depois.
func HostRoutes(root string, config map[string]string) map[string]string {
	sites, _ := filepath.Glob(filepath.Join(root, "sites-enabled", TunnelSitePrefix+"*."+domain.Shared))
	var names []string
	for _, site := range sites {
		names = append(names, strings.TrimPrefix(filepath.Base(site), TunnelSitePrefix))
	}
	slices.Sort(names)
	joined := maps.Clone(config)
	joined[KeySharedNames] = strings.Join(names[:min(len(names), maxSharedNames)], ",")
	return joined
}
