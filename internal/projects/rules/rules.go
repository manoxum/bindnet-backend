// Package rules decide o que se pode publicar: que nomes e que portas. Vale
// sempre, mesmo que o programa de computador se engane ou seja outro.
package rules

import (
	"os"
	"regexp"
	"slices"
	"strconv"
)

var (
	namePattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,38}[a-z0-9])?$`)
	keyPattern  = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// reservedNames sao enderecos do proprio Bindnet ou que as pessoas tomariam por eles.
var reservedNames = []string{"bindnet", "admin", "nginx", "gateway", "portal", "localhost", "mesh-direct", "mesh-gateway"}

// sensitivePorts sao bases de dados, acesso remoto e administracao: nunca se
// publicam, mesmo que alguem peca. A lista existe tambem no programa de
// computador (internal/projects/detect/sensitive.go), que nem as mostra.
var sensitivePorts = []int{
	1080, 1433, 1521, 2375, 2376, 2379, 2380, 3306, 3389, 5037, 5432, 5433, 5671, 5672, 5984, 5985, 5986,
	6379, 6380, 6443, 7687, 8200, 8500, 8531, 8532, 8533, 9042, 9050, 9051, 9092, 9200, 9222, 9229, 9300, 9443,
	10000, 10250, 11211, 15672, 27017, 27018, 27019, 50000,
}

// ValidName aceita um so rotulo DNS, curto e que nao seja do Bindnet.
func ValidName(name string) bool {
	return namePattern.MatchString(name) && !slices.Contains(reservedNames, name)
}

// ValidKey aceita o resumo que identifica o projeto.
func ValidKey(key string) bool { return keyPattern.MatchString(key) }

// ValidPort diz se a porta de um projeto se pode publicar.
func ValidPort(port int) bool {
	if port < 1024 || port > 65535 || port >= 5900 && port <= 5999 || slices.Contains(sensitivePorts, port) {
		return false
	}
	return !ownPort(port)
}

// ValidRelayPort diz se a porta pode ser a do encaminhador: na ponte do Bindnet
// atendem tambem o backend, o painel, a descoberta e o agente.
func ValidRelayPort(port int) bool {
	return port >= 1024 && port <= 65535 && !ownPort(port) && port != 8531 && port != 8532 && port != 8533
}

func ownPort(port int) bool {
	for variable, standard := range map[string]string{"BACKEND_PORT": "8090", "FRONTEND_PORT": "9090", "DISCOVER_PORT": "8531"} {
		value := os.Getenv(variable)
		if value == "" {
			value = standard
		}
		if strconv.Itoa(port) == value || strconv.Itoa(port) == standard {
			return true
		}
	}
	return false
}
