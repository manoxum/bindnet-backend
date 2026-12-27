// Package pushtest imita, em 127.0.0.1, um servico de push e o browser que
// recebe: confere o VAPID e decifra a mensagem. So para testes.
package pushtest

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Message e uma mensagem entregue e ja decifrada.
type Message struct {
	Path, TTL, Urgency string
	Body               []byte
	Claims             map[string]any
}

type Service struct {
	*httptest.Server
	Messages chan Message
	Browser  *ecdh.PrivateKey
	Auth     []byte

	mu     sync.Mutex
	status int
	header http.Header
	hits   int
}

func New(t *testing.T) *Service {
	t.Helper()
	browser, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s := &Service{Messages: make(chan Message, 100), Browser: browser, Auth: []byte("0123456789abcdef"), status: http.StatusCreated}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(s.receive))
	t.Cleanup(s.Close)
	return s
}

// Answer muda a resposta as mensagens seguintes.
func (s *Service) Answer(status int, header http.Header) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.header = status, header
}

func (s *Service) Hits() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.hits
}

func (s *Service) receive(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	status, header := s.status, s.header
	s.hits++
	s.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	claims, err := checkVAPID(r.Header.Get("Authorization"), s.URL)
	if err != nil {
		http.Error(w, err.Error(), http.StatusForbidden)
		return
	}
	plain, err := Decrypt(s.Browser, s.Auth, body)
	if err != nil || r.Header.Get("Content-Encoding") != "aes128gcm" {
		http.Error(w, "nao decifra", http.StatusBadRequest)
		return
	}
	for name, values := range header {
		w.Header()[name] = values
	}
	w.WriteHeader(status)
	if status == http.StatusCreated {
		s.Messages <- Message{Path: r.URL.Path, TTL: r.Header.Get("TTL"), Urgency: r.Header.Get("Urgency"), Body: plain, Claims: claims}
	}
}

func checkVAPID(header, audience string) (map[string]any, error) {
	token, key, ok := strings.Cut(strings.TrimPrefix(header, "vapid t="), ", k=")
	parts := strings.Split(token, ".")
	if !ok || len(parts) != 3 {
		return nil, errors.New("sem VAPID")
	}
	decode := base64.RawURLEncoding.DecodeString
	point, _ := decode(key)
	public, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), point)
	if err != nil {
		return nil, err
	}
	signature, _ := decode(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(signature) != 64 || !ecdsa.Verify(public, digest[:], new(big.Int).SetBytes(signature[:32]), new(big.Int).SetBytes(signature[32:])) {
		return nil, errors.New("assinatura VAPID errada")
	}
	payload, _ := decode(parts[1])
	var claims map[string]any
	if err := json.Unmarshal(payload, &claims); err != nil || claims["aud"] != audience {
		return nil, errors.New("aud errado")
	}
	return claims, nil
}
