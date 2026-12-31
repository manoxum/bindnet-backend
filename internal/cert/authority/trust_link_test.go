package authority

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"
)

func selfSigned(t *testing.T, isCA bool) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Ensaio"},
		NotBefore: time.Now(), NotAfter: time.Now().Add(time.Hour), IsCA: isCA, BasicConstraintsValid: true}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

func TestTrustLink(t *testing.T) {
	ca := selfSigned(t, true)
	known := func(found bool) KnownCA {
		return func(context.Context, string) (string, bool, error) { return ca, found, nil }
	}
	link, status, err := trustLink(context.Background(), ca, known(true))
	if err != nil || status != 200 || !strings.HasPrefix(link, trustLinkPrefix) || len(link) != len(trustLinkPrefix)+64 {
		t.Fatal(link, status, err)
	}
	if _, status, _ := trustLink(context.Background(), ca, known(false)); status != 409 {
		t.Fatal("CA desconhecida aceite", status)
	}
	for _, bad := range []string{"", "lixo", selfSigned(t, false)} {
		if _, status, _ := trustLink(context.Background(), bad, known(true)); status != 400 {
			t.Fatal("aceitou o que não é CA", status)
		}
	}
}
