package webpush

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"time"
)

// tokenLifetime: o RFC 8292 permite ate 24 h.
const tokenLifetime = 12 * time.Hour

// Key e a chave VAPID, que identifica este Bindnet perante o servico de push.
type Key struct {
	private *ecdsa.PrivateKey
	// Public e o applicationServerKey que o browser recebe (base64url).
	Public string
}

// NewKey gera uma chave; secret e a forma de a guardar.
func NewKey() (key Key, secret string, err error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Key{}, "", err
	}
	raw, err := private.Bytes()
	if err != nil {
		return Key{}, "", err
	}
	secret = base64.RawURLEncoding.EncodeToString(raw)
	key, err = LoadKey(secret)
	return key, secret, err
}

func LoadKey(secret string) (Key, error) {
	raw, err := base64.RawURLEncoding.DecodeString(secret)
	if err != nil {
		return Key{}, err
	}
	private, err := ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
	if err != nil {
		return Key{}, err
	}
	public, err := private.PublicKey.Bytes()
	if err != nil {
		return Key{}, err
	}
	return Key{private: private, Public: base64.RawURLEncoding.EncodeToString(public)}, nil
}

// authorization e o cabecalho VAPID para o servico de push de endpoint.
func (k Key) authorization(endpoint *url.URL, contact string, now time.Time) (string, error) {
	claims, err := json.Marshal(map[string]any{
		"aud": endpoint.Scheme + "://" + endpoint.Host, "exp": now.Add(tokenLifetime).Unix(), "sub": contact,
	})
	if err != nil {
		return "", err
	}
	encode := base64.RawURLEncoding.EncodeToString
	unsigned := encode([]byte(`{"typ":"JWT","alg":"ES256"}`)) + "." + encode(claims)
	digest := sha256.Sum256([]byte(unsigned))
	r, s, err := ecdsa.Sign(rand.Reader, k.private, digest[:])
	if err != nil {
		return "", err
	}
	signature := make([]byte, 64)
	r.FillBytes(signature[:32])
	s.FillBytes(signature[32:])
	return "vapid t=" + unsigned + "." + encode(signature) + ", k=" + k.Public, nil
}
