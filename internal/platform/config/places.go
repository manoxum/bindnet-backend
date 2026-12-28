package config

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
