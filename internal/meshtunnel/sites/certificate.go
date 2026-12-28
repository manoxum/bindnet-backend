package sites

import "bindnet/backend/internal/platform/config"

// CertificatePaths segue o layout do nginx-ui usado pela sincronizacao de
// certificados: /etc/nginx/ssl/<nome>/.
func CertificatePaths(domain string) (string, string) {
	dir := config.NginxRoot() + "/ssl/" + domain
	return dir + "/server.crt", dir + "/server.key"
}
