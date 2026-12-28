package config

import "net"

// Os valores por omissao sao os do docker-compose. A instalacao nativa do
// Windows, sem contentores, muda-os pelo ambiente (ver docs/SoT/native.md).

// HostAddress e este computador visto do nginx e do backend.
func HostAddress() string { return Getenv("BINDNET_HOST_ADDRESS", "10.91.0.1") }

// NginxRoot e onde o nginx ve a propria configuracao.
func NginxRoot() string { return Getenv("NGINX_ROOT", "/etc/nginx") }

// DataDir e a pasta privada do backend (credenciais do administrador).
func DataDir() string { return Getenv("DATA_DIR", "/data") }

// EdgeAddress e a porta HTTPS do nginx de borda vista do backend.
func EdgeAddress() string { return Getenv("NGINX_EDGE_ADDRESS", "nginx:443") }

// tunnelPort e a porta do nginx so para os fios que outros nos abrem ate este. Nela ha um
// site so, o canal direto: por ali nao se chega aos outros pelo nome.
const tunnelPort = "8534"

// TunnelAddress e essa porta vista do backend.
func TunnelAddress() string { return tunnelAt(EdgeAddress()) }

func tunnelAt(edge string) string {
	host, _, err := net.SplitHostPort(edge)
	if err != nil {
		host = edge
	}
	return net.JoinHostPort(host, tunnelPort)
}

// TunnelListen e onde o nginx a escuta. Num contentor nao se publica; sem contentores, so
// este computador lhe chega.
func TunnelListen() string { return tunnelListen(EdgeAddress()) }

func tunnelListen(edge string) string {
	if host, _, err := net.SplitHostPort(edge); err == nil && net.ParseIP(host) != nil {
		return tunnelAt(edge)
	}
	return tunnelPort
}
