package channel

import (
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
)

// A assinatura de um envio cobre nome, tamanho e conteudo: mudar qualquer um
// invalida-a, e uma transferencia longa conta a janela desde o inicio.
func TestSendSignatureBindsNameSizeAndDigest(t *testing.T) {
	key := strings.Repeat("ab", 32)
	p := pairing.Pairing{ID: "id", SharedKey: key}
	path := "/api/mesh/pairing/id/files/inbox"
	started := time.Now()
	ts := started.Unix()
	sig := pairing.Sign(key, "PUT", path, ts, Canonical("a.txt", 10, "dead", ""))
	ok := func(body []byte, at time.Time) error {
		return pairing.SignedAt(p, "PUT", path, strconv.FormatInt(ts, 10), sig, body, at)
	}
	if err := ok(Canonical("a.txt", 10, "dead", ""), started); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{Canonical("b.txt", 10, "dead", ""), Canonical("a.txt", 11, "dead", ""), Canonical("a.txt", 10, "beef", ""), Canonical("a.txt", 10, "dead", "outro")} {
		if ok(bad, started) == nil {
			t.Fatal("a assinatura devia cobrir nome, tamanho, conteudo e destino")
		}
	}
	// o relogio ao fim de um envio demorado nao conta: vale o instante do inicio.
	if err := ok(Canonical("a.txt", 10, "dead", ""), started.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if ok(Canonical("a.txt", 10, "dead", ""), started.Add(10*time.Minute)) == nil {
		t.Fatal("um pedido antigo devia ser recusado")
	}
}

// Com o SHA-256 a vista, quem nao tem a chave e recusado antes de enviar o corpo.
func TestAnnouncedChecksTheSignatureBeforeTheBody(t *testing.T) {
	pr := pairing.Pairing{ID: "11111111-2222-4333-8444-555555555555", SharedKey: strings.Repeat("ab", 32)}
	digest := strings.Repeat("0f", 32)
	ask := func(key, query string) (string, error) {
		path, now := "/api/mesh/pairing/"+pr.ID+"/files/inbox", time.Now()
		r := httptest.NewRequest("PUT", path+query, nil)
		r.Header.Set(pairing.HeaderTimestamp, strconv.FormatInt(now.Unix(), 10))
		r.Header.Set(pairing.HeaderSignature, pairing.Sign(key, "PUT", path, now.Unix(), Canonical("a.jpg", 4, digest, "")))
		return Announced(pr, r, "a.jpg", 4, "", now)
	}
	if got, err := ask(pr.SharedKey, "?sha256="+digest); err != nil || got != digest {
		t.Fatalf("envio legítimo recusado: %q %v", got, err)
	}
	if _, err := ask(strings.Repeat("cd", 32), "?sha256="+digest); err == nil {
		t.Fatal("assinatura de outra chave aceite")
	}
	if _, err := ask(pr.SharedKey, "?sha256=xyz"); err == nil {
		t.Fatal("SHA-256 inválido aceite")
	}
	if got, err := ask("", ""); err != nil || got != "" {
		t.Fatal("quem não diz o SHA-256 (versão antiga) confere-se no fim")
	}
}
