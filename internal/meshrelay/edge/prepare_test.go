// Package edge experimenta a repartilha com nginx de verdade: tres instancias
// com os sites que o Bindnet gera (A usa, B repassa, C serve) e o backend dos
// tres neste processo. So corre com BINDNET_NGINX_DIR (ver run.sh).
package edge

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/exposure/sites"
	"bindnet/backend/internal/meshtunnel/entrances"
	"bindnet/backend/internal/meshtunnel/tunnels"
	"bindnet/backend/internal/meshtunnel/tunnels/neighbours"
	"bindnet/backend/internal/pairing"
	projects "bindnet/backend/internal/projects/site"
)

const (
	service = "app.c.bnet.com" // chega a A por B
	direct  = "app.d.bnet.com" // o mesmo C, emparelhado diretamente com A
	fpA     = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	fpC     = "cccccccccccccccccccccccccccccccc"
	idAB    = "11111111-1111-4111-8111-111111111111"
	idBC    = "22222222-2222-4222-8222-222222222222"
	key     = "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="
	ipA     = "127.0.1.1"
	ipB     = "127.0.1.2"
	ipC     = "127.0.1.3"
	refused = "127.0.1.9"
	project = "ensaio.c.dev" // um projeto em desenvolvimento, nunca oferecido
)

func root(t *testing.T) string {
	dir := os.Getenv("BINDNET_NGINX_DIR")
	if dir == "" {
		t.Skip("BINDNET_NGINX_DIR nao definido")
	}
	return dir
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

type authority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  string
}

func newAuthority(t *testing.T, name string) authority {
	private, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &private.PublicKey, private)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	return authority{cert, private, string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))}
}

// issue grava o certificado onde os sites gerados o procuram.
func (a authority) issue(t *testing.T, node, name string, names ...string) {
	private, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: names[0]}, DNSNames: names, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, template, a.cert, &private.PublicKey, a.key)
	raw, _ := x509.MarshalECPrivateKey(private)
	dir := filepath.Join(node, "ssl", name)
	write(t, filepath.Join(dir, "server.crt"), string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})))
	write(t, filepath.Join(dir, "server.key"), string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: raw})))
}

// shown e um certificado como aquele com que um no se mostra (ver sealed/identity.go):
// o nginx recusa o de uma autoridade.
func shown() tls.Certificate {
	private, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "bindnet"}, NotBefore: time.Unix(0, 0), NotAfter: time.Now().Add(24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}
	der, _ := x509.CreateCertificate(rand.Reader, template, template, &private.PublicKey, private)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: private}
}

var listenPattern = regexp.MustCompile(`listen (443 ssl|8534 ssl|80);`)

// site adapta so os enderecos: cada nginx fica no seu IP, e o backend neste
// processo. Tudo o resto e o que o Bindnet grava.
func site(t *testing.T, node, ip, name, content string) {
	content = regexp.MustCompile(`(?m)^\s*listen \[::\].*\n`).ReplaceAllString(content, "")
	content = listenPattern.ReplaceAllString(content, "listen "+ip+":$1;")
	content = strings.ReplaceAll(content, "10.91.0.1:8090", ip+":8090")
	content = strings.ReplaceAll(content, "server 127.0.0.1:443;", "server "+ip+":443;")
	write(t, filepath.Join(node, "conf.d", name+".conf"), content)
}

func TestPrepare(t *testing.T) {
	dir := root(t)
	a, b, c := filepath.Join(dir, "a"), filepath.Join(dir, "b"), filepath.Join(dir, "c")
	caA, caB, caC := newAuthority(t, "CA A"), newAuthority(t, "CA B"), newAuthority(t, "CA C")
	write(t, filepath.Join(dir, "ca-a.pem"), caA.pem)
	write(t, filepath.Join(dir, "ca-c.pem"), caC.pem)
	write(t, filepath.Join(dir, "ca-b.pem"), caB.pem)
	closed := neighbours.List{Refused: []string{refused}}
	for _, tunnel := range tunnels.Separate(
		[]tunnels.Tunnel{{Domain: direct, Owner: "C", Hops: []string{ipC}, Pairing: idBC, Token: pairing.EdgeToken(idBC, key), Neighbours: closed}},
		[]tunnels.Tunnel{{Domain: service, Owner: "C\nreturn 500;", Via: "B", Hops: []string{ipB}, Pairing: idAB, Token: pairing.EdgeToken(idAB, key), RelayTo: fpC, Neighbours: closed}}) {
		caA.issue(t, a, tunnels.CertificateName(tunnel), tunnel.Domain, "*."+tunnel.Domain)
		site(t, a, ipA, tunnel.Domain, tunnels.Render(tunnel))
	}
	caB.issue(t, b, entrances.DirectCertificateName, pairing.DirectDomain)
	site(t, b, ipB, "direct", entrances.RenderDirect(nil, nil, "8090"))
	caB.issue(t, b, entrances.GatewayCertificateName, entrances.GatewayDomain)
	site(t, b, ipB, "gateway", entrances.RenderGateway("https://b.example.org", nil, nil, "8531", "8090"))
	caC.issue(t, c, "projeto", project)
	site(t, c, ipC, "projeto", projects.Render(projects.Spec{Name: "ensaio", Domain: project, CertPath: "/etc/nginx/ssl/projeto/server.crt", KeyPath: "/etc/nginx/ssl/projeto/server.key", Bridge: ipC, Port: 5173, RelayPort: 9}))
	caC.issue(t, c, entrances.DirectCertificateName, pairing.DirectDomain)
	own := []entrances.Name{{Name: service}, {Name: direct}}
	site(t, c, ipC, "direct", entrances.RenderDirect(own, nil, "8090"))
	for _, name := range []string{service, direct} {
		caC.issue(t, c, name, name)
		site(t, c, ipC, name, strings.ReplaceAll(sites.Render(name, "svc.local.com", false, false), "server 127.0.0.1:80;", "server "+ipC+":8000;"))
	}
}
