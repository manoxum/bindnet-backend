package signin_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"testing"

	"github.com/go-webauthn/webauthn/protocol/webauthncbor"
)

// authenticator faz o papel do navegador e do aparelho da pessoa: assina o que o
// servidor pediu, a partir da origem em que a pagina estiver aberta.
type authenticator struct {
	key     *ecdsa.PrivateKey
	id      []byte
	origin  string
	rpID    string
	counter uint32
}

func newAuthenticator(t *testing.T, origin string) *authenticator {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 24)
	_, _ = rand.Read(id)
	return &authenticator{key: key, id: id, origin: origin, rpID: "admin.bindnet.local.com"}
}

var b64 = base64.RawURLEncoding

func (a *authenticator) clientData(kind, challenge string) []byte {
	data, _ := json.Marshal(map[string]any{"type": kind, "challenge": challenge, "origin": a.origin, "crossOrigin": false})
	return data
}

func (a *authenticator) data(flags byte) []byte {
	a.counter++
	party := sha256.Sum256([]byte(a.rpID))
	return binary.BigEndian.AppendUint32(append(party[:], flags), a.counter)
}

// create responde a um pedido de registo.
func (a *authenticator) create(t *testing.T, challenge string) map[string]any {
	t.Helper()
	public, err := webauthncbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1,
		-2: a.key.X.FillBytes(make([]byte, 32)), -3: a.key.Y.FillBytes(make([]byte, 32))})
	if err != nil {
		t.Fatal(err)
	}
	data := append(a.data(0x45), make([]byte, 16)...)
	data = append(binary.BigEndian.AppendUint16(data, uint16(len(a.id))), a.id...)
	object, err := webauthncbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": append(data, public...)})
	if err != nil {
		t.Fatal(err)
	}
	return a.wrap(map[string]any{"attestationObject": b64.EncodeToString(object), "clientDataJSON": b64.EncodeToString(a.clientData("webauthn.create", challenge))})
}

// get responde a um desafio de entrada.
func (a *authenticator) get(t *testing.T, challenge string) map[string]any {
	t.Helper()
	client, data := a.clientData("webauthn.get", challenge), a.data(0x05)
	hash := sha256.Sum256(client)
	digest := sha256.Sum256(append(append([]byte{}, data...), hash[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, a.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return a.wrap(map[string]any{"authenticatorData": b64.EncodeToString(data), "clientDataJSON": b64.EncodeToString(client), "signature": b64.EncodeToString(signature)})
}

func (a *authenticator) wrap(response map[string]any) map[string]any {
	id := b64.EncodeToString(a.id)
	return map[string]any{"id": id, "rawId": id, "type": "public-key", "response": response}
}
