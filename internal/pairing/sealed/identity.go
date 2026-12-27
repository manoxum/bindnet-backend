// Package sealed leva os pedidos a outro no emparelhado sempre da mesma maneira,
// seja qual for o meio: TLS 1.3 de ponta a ponta, em que o outro no prova quem e
// com a CA do emparelhamento e este com um token preso a ligacao (ver
// signing.Bound). Quem leva os bytes (rede local, agente, servidor do gateway) so
// ve o TLS.
package sealed

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"sync"
	"time"
)

// identity e o certificado com que este no se mostra. Nao diz quem e nem vale por
// si: o token e que o liga ao emparelhamento. A chave so existe em memoria.
var identity = sync.OnceValue(func() tls.Certificate {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err) // sem numeros ao acaso nada disto e seguro
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "bindnet"},
		// Um relogio errado do outro lado nao pode recusar o certificado.
		NotBefore: time.Unix(0, 0), NotAfter: time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		panic(err)
	}
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
})

// Certificate e o certificado (DER) com que este no se mostra.
func Certificate() []byte { return identity().Certificate[0] }
