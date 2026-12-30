package phone

import "net/http"

type device struct {
	Name    string `json:"name"`
	IP      string `json:"ip"`
	Blocked bool   `json:"blocked"`
	// Self: e o proprio celular que pede.
	Self bool `json:"self"`
}

// view e o que o celular sabe do hotspot. Sem permissao vai so allowed=false. A senha nunca
// vai aqui: pede-se a parte, e fica registada.
type view struct {
	Allowed bool `json:"allowed"`
	// State: off, starting, on ou refused (ha outro DHCP na porta).
	State   string   `json:"state,omitempty"`
	Channel string   `json:"channel,omitempty"`
	Band    string   `json:"band,omitempty"`
	Wired   bool     `json:"wired,omitempty"`
	Open    bool     `json:"open,omitempty"`
	SSID    string   `json:"ssid,omitempty"`
	Devices []device `json:"devices,omitempty"`
	// ViaHotspot: o pedido vem pelo proprio hotspot; desliga-lo corta quem pede.
	ViaHotspot bool `json:"viaHotspot,omitempty"`
}

func stateOf(status map[string]any) string {
	text, _ := status["status"].(string)
	running, _ := status["running"].(bool)
	switch {
	case text == "refused":
		return "refused"
	case text == "starting":
		return "starting"
	case running:
		return "on"
	}
	return "off"
}

// current junta o estado, a rede e quem esta ligado; source e o IP de quem pede.
func current(m machine, r *http.Request, source string) (view, error) {
	status, err := m.Status(r.Context())
	if err != nil {
		return view{}, err
	}
	config, err := m.Config(r.Context())
	if err != nil {
		return view{}, err
	}
	v := view{Allowed: true, State: stateOf(status), Wired: config["HOTSPOT_LINK"] == "wired"}
	v.Channel, _ = status["channel"].(string)
	v.Band, _ = status["band"].(string)
	if !v.Wired {
		v.SSID, v.Open = config["WIFI_SSID"], config["WIFI_OPEN"] == "true"
	}
	if v.State == "off" || v.State == "refused" {
		return v, nil
	}
	list, err := m.Devices(r)
	if err != nil {
		// Sem a lista nao se sabe se o pedido vem pelo hotspot: conta como se viesse.
		v.ViaHotspot = true
		return v, nil
	}
	for i := range list {
		list[i].Self = source != "" && list[i].IP == source
		v.ViaHotspot = v.ViaHotspot || list[i].Self
	}
	v.Devices = list
	return v, nil
}
