package edgenames

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"bindnet/backend/internal/dns/names"
)

var nginxServerNameRegex = regexp.MustCompile(`(?s)\bserver_name\s+([^;]+);`)

type Server struct {
	Name   string `json:"name"`
	Zone   string `json:"zone"`
	Source string `json:"source"`
	Kind   string `json:"kind"`
	File   string `json:"file,omitempty"`
}

// Um ficheiro de configuracao nunca chega a isto; um registo fora do sitio sim.
const maxConfigBytes = 1 << 20

// notConfig diz as pastas da raiz onde o nginx escreve: registos e ficheiros temporarios. No Windows o registo
// de acessos fica em logs/, dentro da mesma raiz, e lia-se inteiro (centenas de MB) a cada procura.
func notConfig(root, path string) bool {
	relative, err := filepath.Rel(root, path)
	return err == nil && (relative == "logs" || relative == "temp" || relative == "bindnet-logs")
}

func Scan(root string) []Server {
	serversByName := map[string]Server{}
	if _, err := os.Stat(root); err != nil {
		return nil
	}
	_ = filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() {
			if notConfig(root, path) {
				return filepath.SkipDir
			}
			return nil
		}
		// Stat segue as ligacoes de sites-enabled.
		if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > maxConfigBytes {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		for _, match := range nginxServerNameRegex.FindAllStringSubmatch(stripNginxComments(string(data)), -1) {
			for _, token := range strings.Fields(match[1]) {
				if server, ok := normalizeNginxServer(token, root, path); ok {
					// Declarado como host e como *.zona: a zona cobre os dois.
					if existing, seen := serversByName[server.Name]; seen && existing.Kind == "zona" {
						continue
					}
					serversByName[server.Name] = server
				}
			}
		}
		return nil
	})

	servers := make([]Server, 0, len(serversByName))
	for _, server := range serversByName {
		servers = append(servers, server)
	}
	sort.Slice(servers, func(i, j int) bool { return servers[i].Name < servers[j].Name })
	return servers
}

func normalizeNginxServer(value, root, path string) (Server, bool) {
	trimmed := strings.TrimSpace(value)
	name := names.NormalizeZone(trimmed)
	if name == "" || name == "_" || strings.ContainsAny(name, "$~") || !names.ValidDomain(name) {
		return Server{}, false
	}
	kind := "host"
	if strings.HasPrefix(trimmed, "*.") {
		kind = "zona"
	}
	file, err := filepath.Rel(root, path)
	if err != nil {
		file = path
	}
	return Server{Name: name, Zone: name, Source: "nginx-ui", Kind: kind, File: file}, true
}

func stripNginxComments(raw string) string {
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		if idx := strings.IndexByte(line, '#'); idx >= 0 {
			lines[i] = line[:idx]
		}
	}
	return strings.Join(lines, "\n")
}
