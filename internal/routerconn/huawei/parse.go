// parse.go interpreta o texto devolvido pelos comandos de leitura. O
// formato exato (cabeçalhos, ordem das colunas) ainda não foi confirmado
// contra uma captura completa do firmware real - os ensaios usam um
// router falso com este mesmo formato; reconfirme antes de usar a sério
// (ver nota em login.go).
package huawei

import (
	"regexp"
	"strings"

	"bindnet/backend/internal/routerconn"
)

var macInLine = regexp.MustCompile(`[0-9a-fA-F]{2}(:[0-9a-fA-F]{2}){5}`)
var ipInLine = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`)

// parseDHCPUsers lê "display dhcp server user all": uma linha por aparelho
// com IP e MAC, nome no fim ou "*" quando o DHCP não o deu.
func parseDHCPUsers(text string) []Client {
	var clients []Client
	for _, line := range strings.Split(text, "\n") {
		mac := macInLine.FindString(line)
		ip := ipInLine.FindString(line)
		if mac == "" || ip == "" {
			continue
		}
		clients = append(clients, Client{MAC: strings.ToLower(mac), IP: ip, Hostname: hostnameTail(line), Wired: true})
	}
	return clients
}

// parseWifiAssoc lê "display wifi associate": mesma forma, aparelhos por Wi-Fi.
func parseWifiAssoc(text string) []Client {
	clients := parseDHCPUsers(text)
	for i := range clients {
		clients[i].Wired = false
	}
	return clients
}

// hostnameTail devolve o último campo da linha, se não for o MAC nem o IP.
func hostnameTail(line string) string {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return "*"
	}
	last := fields[len(fields)-1]
	if macInLine.MatchString(last) || ipInLine.MatchString(last) {
		return "*"
	}
	return last
}

// mergeClients junta DHCP e Wi-Fi, sem duplicar por MAC.
func mergeClients(dhcp, wifi []Client) []Client {
	seen := map[string]bool{}
	var all []Client
	for _, list := range [][]Client{dhcp, wifi} {
		for _, client := range list {
			if seen[client.MAC] {
				continue
			}
			seen[client.MAC] = true
			all = append(all, client)
		}
	}
	return all
}

// parseFilterState lê "lan mac filter": o modo numa linha "Mac filter mode : <valor>"
// e um MAC por linha a seguir.
func parseFilterState(text string) FilterState {
	state := FilterState{Mode: FilterOff}
	for _, line := range strings.Split(text, "\n") {
		lower := strings.ToLower(line)
		switch {
		case strings.Contains(lower, "filter mode") && strings.Contains(lower, "permit"):
			state.Mode = FilterAllow
		case strings.Contains(lower, "filter mode") && strings.Contains(lower, "deny"):
			state.Mode = FilterDeny
		case strings.Contains(lower, "filter mode"):
			state.Mode = FilterOff
		default:
			if mac, err := routerconn.ValidateMAC(macInLine.FindString(line)); err == nil && macInLine.MatchString(line) {
				state.Entries = append(state.Entries, mac)
			}
		}
	}
	return state
}
