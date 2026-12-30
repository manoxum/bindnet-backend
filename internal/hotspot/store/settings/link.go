package settings

import (
	"errors"
	"regexp"
	"strings"
)

var portName = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,15}$`)

// Wired diz se os clientes chegam por cabo (router como ponto de acesso).
func Wired(config map[string]string) bool { return config["HOTSPOT_LINK"] == "wired" }

// ClientInterface e a interface por onde os clientes chegam: e nela que valem os limites.
func ClientInterface(config map[string]string) string {
	if Wired(config) {
		return strings.TrimSpace(config["LAN_INTERFACE"])
	}
	return strings.TrimSpace(config["WIFI_INTERFACE"])
}

// checkLink valida o que o painel grava; as recusas que dependem da maquina sao do worker.
func checkLink(clean map[string]string) error {
	if link, ok := clean["HOTSPOT_LINK"]; ok && link != "wifi" && link != "wired" {
		return errors.New("HOTSPOT_LINK deve ser 'wifi' ou 'wired'")
	}
	port := clean["LAN_INTERFACE"]
	if port == "" {
		return nil
	}
	if !portName.MatchString(port) {
		return errors.New("LAN_INTERFACE invalida")
	}
	if Wired(clean) && port == clean["INTERNET_INTERFACE"] {
		return errors.New("a porta do hotspot por cabo nao pode ser a interface de internet")
	}
	return nil
}
