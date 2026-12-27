package pairtest

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/pairing/agree"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/signing"
)

// Phone faz o que o app Android faz, com o protocolo verdadeiro.
type Phone struct {
	model.Pairing
	Me protocol.Identity
}

// NewPhone faz um celular; role diz se foi ele que pediu.
func NewPhone(t testing.TB, fingerprint, role string) *Phone {
	ca, _ := Authority(t)
	private, public, err := signing.NewKeyPair()
	if err != nil {
		t.Fatal(err)
	}
	one := &Phone{Me: protocol.Identity{Fingerprint: fingerprint, NodeName: "Pixel", CA: ca}}
	one.Pairing = model.Pairing{ID: model.NewID(), Role: role, PrivateKey: private, PublicKey: public, SignatureVersion: signing.ProtocolVersion}
	one.Handshake.Nonce = signing.NewNonce(signing.NonceSize)
	return one
}

// Request e o pedido, com compromisso; secret (hexadecimal) quando leu o QR.
func (o *Phone) Request(secret string) protocol.RequestMessage {
	mine, _ := agree.Parties(o.Pairing, o.Me, "")
	message := protocol.RequestMessage{ID: o.ID, Fingerprint: o.Me.Fingerprint, NodeName: o.Me.NodeName, DiscoverPort: "0", PublicKey: o.PublicKey,
		CA: o.Me.CA, Consume: true, Mobile: true, Commitment: signing.Commitment(o.ID, mine)}
	if secret != "" {
		message.InviteProof = signing.PhoneProof(secret, o.ID, mine)
	}
	return message
}

// Learn guarda quem respondeu e faz a chave.
func (o *Phone) Learn(t testing.TB, fingerprint, publicKey, ca string) {
	shared, err := signing.DeriveSharedKey(o.PrivateKey, publicKey)
	if err != nil {
		t.Fatal(err)
	}
	o.PeerFingerprint, o.PeerPublicKey, o.PeerCA, o.SharedKey = fingerprint, publicKey, ca, shared
}

// Code e o codigo que o celular mostra, com o numero do outro lado.
func (o *Phone) Code(nonce string) string {
	issuer, receiver := agree.Parties(o.Pairing, o.Me, nonce)
	return signing.Code(o.ID, issuer, receiver)
}

// Call faz um pedido a API entre nos, assinado quando ja ha chave.
func (o *Phone) Call(handler http.Handler, method, suffix string, body any) *httptest.ResponseRecorder {
	var raw []byte
	if body != nil {
		raw, _ = json.Marshal(body)
	}
	path := "/api/mesh/pairing/" + o.ID + suffix
	r, w := httptest.NewRequest(method, path, bytes.NewReader(raw)), httptest.NewRecorder()
	if o.SharedKey != "" {
		protocol.SignRequest(r.Header, o.Pairing, method, path, raw)
	}
	handler.ServeHTTP(w, r)
	if o.SharedKey != "" && w.Code == http.StatusOK && w.Header().Get(signing.HeaderSignature) != "" {
		if err := protocol.CheckAnswer(w.Header(), o.Pairing, path, r.Header.Get(signing.HeaderProof), w.Body.Bytes()); err != nil {
			w.Code = http.StatusBadGateway // o app deitava fora a resposta
		}
	}
	return w
}
