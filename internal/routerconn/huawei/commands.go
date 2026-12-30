package huawei

// Comandos fechados do firmware, vistos na sessão partilhada por `screen`
// (WORKSTATE.md). Literais fixos: nenhum parâmetro do operador entra aqui
// por formatação de texto livre - só nos campos já validados por
// routerconn.ValidateMAC/ValidateIP, interpolados em connector.go.
const (
	cmdListDHCPUsers  = "display dhcp server user all"
	cmdListWifiAssoc  = "display wifi associate"
	cmdShowMacFilter  = "lan mac filter"
	cmdAddWifiFilter  = "add wifi filter mac "
	cmdDelWifiFilter  = "del wifi filter mac "
	cmdEnableFilter   = "lan mac filter enable"
	cmdFirewallAdd    = "firewall rule add deny ip "
	cmdFirewallDelete = "firewall rule delete deny ip "

	// errorMarker: o firmware devolve uma linha com isto quando um comando
	// fechado falha (parâmetro inválido, entrada já existente). Visto na
	// sessão partilhada - a confirmar com mais exemplos antes de produção.
	errorMarker = "Error:"
)

// Client é um aparelho que o router conhece, por DHCP ou por associação Wi-Fi.
// Tags JSON em minúsculas: é o que a rota do painel devolve (internal/routerconn/panel).
type Client struct {
	MAC      string `json:"mac"`
	IP       string `json:"ip"`
	Hostname string `json:"hostname,omitempty"`
	Wired    bool   `json:"wired"`
}

// FilterMode é o estado do filtro por MAC do router.
type FilterMode string

const (
	FilterOff   FilterMode = "off"
	FilterAllow FilterMode = "allow" // só os da lista entram - ver EnableAllowListMode.
	FilterDeny  FilterMode = "deny"  // os da lista ficam de fora; os outros entram.
)

// FilterState é o que `display` do filtro devolve: o modo e as entradas atuais.
type FilterState struct {
	Mode    FilterMode `json:"mode"`
	Entries []string   `json:"entries"` // MACs, já normalizados (routerconn.ValidateMAC).
}
