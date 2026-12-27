// Package sealedtest faz, nos testes, de outro no visto por TLS: a autoridade de
// certificados dele e o canal direto do seu nginx.
package sealedtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/signing"
)

// Authority e a autoridade de certificados de um no.
type Authority struct {
	PEM  string
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

// New faz uma autoridade.
func New(t testing.TB) *Authority {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "CA de ensaio"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	return &Authority{PEM(der), cert, key}
}

// PEM escreve um certificado como os ficheiros o guardam.
func PEM(der []byte) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// Leaf emite um certificado para names.
func (a *Authority) Leaf(t testing.TB, names ...string) tls.Certificate {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	template := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: names[0]}, DNSNames: names, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, a.cert, &key.PublicKey, a.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// Edge e o canal direto do no: so TLS 1.3, pede o certificado a quem liga e diz a
// next o que o nginx diria. Um no antigo nao tem ReadyPath: next responde-lhe.
func (a *Authority) Edge(t testing.TB, old bool, next http.Handler) *httptest.Server {
	return a.Named(t, netaddr.DirectDomain, old, next)
}

// Named faz o mesmo com um certificado para outro nome.
func (a *Authority) Named(t testing.TB, name string, old bool, next http.Handler) *httptest.Server {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/_bindnet/sealed" && !old {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		Tell(r)
		next.ServeHTTP(w, r)
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{a.Leaf(t, name)}, MinVersion: tls.VersionTLS13, ClientAuth: tls.RequestClientCert}
	server.StartTLS()
	t.Cleanup(func() { server.CloseClientConnections(); server.Close() })
	return server
}

// Tell poe no pedido o que o nginx viu da ligacao.
func Tell(r *http.Request) {
	r.Header.Del(signing.HeaderClientCertificate)
	r.Header.Del("X-Bindnet-TLS-Version")
	if r.TLS != nil {
		r.Header.Set("X-Bindnet-TLS-Version", map[uint16]string{tls.VersionTLS12: "TLSv1.2", tls.VersionTLS13: "TLSv1.3"}[r.TLS.Version])
		if len(r.TLS.PeerCertificates) > 0 {
			r.Header.Set(signing.HeaderClientCertificate, url.PathEscape(PEM(r.TLS.PeerCertificates[0].Raw)))
		}
	}
	_, port, _ := net.SplitHostPort(r.RemoteAddr)
	r.Header.Set("X-Original-Port", port)
}

// Show poe no pedido o token do emparelhamento preso ao certificado der, tal como
// chega do nginx de quem o recebe.
func Show(header http.Header, id, sharedKey string, der []byte) {
	header.Set(signing.HeaderBound, signing.Bound(id, sharedKey, der))
	header.Set(signing.HeaderClientCertificate, url.PathEscape(PEM(der)))
	header.Set("X-Bindnet-TLS-Version", "TLSv1.3")
}
