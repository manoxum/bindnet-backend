// No Windows o serviço não tem (nem deve ter) direitos para juntar raízes: a pessoa confirma
// no programa do Bindnet, aberto pelo painel com bindnet://trust-ca/<impressão digital>.
package authority

import (
	"context"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
)

const trustLinkPrefix = "bindnet://trust-ca/"

// KnownCA devolve o PEM de uma CA que este backend já conhece, pela impressão digital.
type KnownCA func(ctx context.Context, fingerprint string) (string, bool, error)

// Fingerprint é o SHA-256, em hexadecimal, do DER de um certificado PEM de CA.
func Fingerprint(certificatePEM string) (string, error) {
	block, _ := pem.Decode([]byte(certificatePEM))
	if block == nil || block.Type != "CERTIFICATE" {
		return "", errors.New("não é um certificado PEM")
	}
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return "", err
	}
	if !certificate.IsCA {
		return "", errors.New("o certificado não é uma CA")
	}
	sum := sha256.Sum256(block.Bytes)
	return hex.EncodeToString(sum[:]), nil
}

// trustLink responde com o endereço que abre o programa; known só aceita CAs que o programa
// depois consegue pedir de volta.
func trustLink(ctx context.Context, certificatePEM string, known KnownCA) (string, int, error) {
	fingerprint, err := Fingerprint(certificatePEM)
	if err != nil {
		return "", 400, err
	}
	_, found, err := known(ctx, fingerprint)
	if err != nil {
		return "", 500, err
	}
	if !found {
		return "", 409, errors.New("esta CA não está guardada neste Bindnet: emparelhe primeiro o outro computador")
	}
	return trustLinkPrefix + fingerprint, 200, nil
}
