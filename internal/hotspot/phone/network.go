package phone

import (
	"encoding/json"
	"net/http"
	"strings"
)

// network muda o nome e a senha. Senha vazia mantem a que esta. Desligado, so grava.
func (s *service) network(c call) {
	var input struct {
		SSID     string `json:"ssid"`
		Password string `json:"password"`
	}
	if json.Unmarshal(c.body, &input) != nil {
		http.Error(c.w, "corpo inválido", http.StatusBadRequest)
		return
	}
	config, err := s.machine.Config(c.r.Context())
	if err != nil {
		http.Error(c.w, err.Error(), http.StatusInternalServerError)
		return
	}
	ssid := strings.TrimSpace(input.SSID)
	switch {
	case config["HOTSPOT_LINK"] == "wired":
		http.Error(c.w, "por cabo não há nome nem senha da rede", http.StatusConflict)
		return
	case ssid == "" || len(ssid) > 32:
		http.Error(c.w, "O nome da rede precisa de 1 a 32 caracteres.", http.StatusBadRequest)
		return
	case input.Password != "" && len(input.Password) < 8:
		http.Error(c.w, "A senha precisa de pelo menos 8 caracteres.", http.StatusBadRequest)
		return
	case len(input.Password) > 63:
		http.Error(c.w, "A senha pode ter no máximo 63 caracteres.", http.StatusBadRequest)
		return
	}
	values := map[string]string{"WIFI_SSID": ssid}
	if input.Password != "" && config["WIFI_OPEN"] != "true" {
		values["WIFI_PASSWORD"] = input.Password
	}
	if err := s.machine.Save(c.r.Context(), values); err != nil {
		http.Error(c.w, err.Error(), http.StatusBadRequest)
		return
	}
	s.audit(c, "config_changed", map[string]any{"section": "hotspot", "password": values["WIFI_PASSWORD"] != ""})
	status, err := s.machine.Status(c.r.Context())
	if err == nil {
		if state := stateOf(status); state == "on" || state == "starting" {
			err = s.machine.Apply()
		}
	}
	if err != nil {
		http.Error(c.w, "rede guardada, mas não foi aplicada: "+err.Error(), http.StatusBadGateway)
		return
	}
	s.show(c)
}
