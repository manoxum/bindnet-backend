package edge

import (
	"bytes"
	"context"
	"crypto/tls"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/meshtunnel/entrances"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/signing"
)

func (r *rig) get(t *testing.T, client *http.Client, method, address string, body io.Reader, header ...string) (*http.Response, string) {
	t.Helper()
	request, _ := http.NewRequest(method, address, body)
	for i := 0; i+1 < len(header); i += 2 {
		request.Header.Set(header[i], header[i+1])
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	return response, string(raw)
}

func TestEdgeUse(t *testing.T) {
	r := start(t)
	// Um browser em A tenta falar em nome de outro no: A apaga os cabecalhos.
	request, _ := http.NewRequest("GET", "https://"+service, nil)
	request.URL = &url.URL{Scheme: "https", Host: service, Opaque: "//" + service + "/a%2Fb//c/../d?x=%20y"}
	request.Header.Set(pairing.HeaderRelayFor, strings.Repeat("e", 32))
	request.Header.Set("Cookie", "sessao=1")
	response, err := r.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	t.Logf("%d; caminho no servico: %s", response.StatusCode, r.path)
	if response.StatusCode != 200 || r.path != "/a%2Fb//c/../d?x=%20y" {
		t.Error("o caminho nao chegou como foi pedido")
	}
	if r.asked.Get(pairing.HeaderRelayFor) != fpA || !holds(&http.Request{Header: r.asked}, idBC) || r.asked.Get("X-Original-Host") != service {
		t.Errorf("C foi perguntado com %v", r.asked)
	}
	for name := range r.origin {
		if strings.HasPrefix(name, "X-Bindnet") {
			t.Errorf("o servico recebeu %s", name)
		}
	}
	if r.origin.Get("Cookie") != "sessao=1" {
		t.Error("o servico perdeu os cabecalhos dele")
	}
	response, _ = r.get(t, r.client, "POST", "https://"+service+"/upload", bytes.NewReader(make([]byte, 40<<20)))
	if response.Header.Get("X-Size") != time.Duration(40<<20).String() {
		t.Errorf("envio de 40 MB: %v", response.Header)
	}
}

func TestEdgeRefuses(t *testing.T) {
	r := start(t)
	if response, _ := r.get(t, r.from(refused), "GET", "https://"+service+"/", nil); response.StatusCode != 403 {
		t.Errorf("um vizinho usou o tunel repassado: %d", response.StatusCode)
	}
	if response, _ := r.get(t, r.from(refused), "GET", "https://"+direct+"/", nil); response.StatusCode != 403 {
		t.Errorf("um vizinho usou o tunel direto: %d", response.StatusCode)
	}
	mine, thief := newAuthority(t, "eu").client(), newAuthority(t, "ladrao").client()
	config := &tls.Config{InsecureSkipVerify: true, ServerName: pairing.DirectDomain, Certificates: []tls.Certificate{mine}}
	toB := &http.Client{Transport: &http.Transport{TLSClientConfig: config, DisableKeepAlives: true}}
	host := pairing.DirectDomain
	ask := func(address string, header ...string) int {
		request, _ := http.NewRequest("GET", address, nil)
		request.Host = host
		for i := 0; i < len(header); i += 2 {
			request.Header.Set(header[i], header[i+1])
		}
		response, err := toB.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}
	token := signing.Bound(idAB, key, mine.Certificate[0])
	for name, got := range map[string][2]int{
		"token em claro":          {ask("http://"+ipB+"/", pairing.HeaderRelayTo, fpC, "X-Bindnet-Host", service, pairing.HeaderBound, token), 404},
		"claro, em /_bindnet/":    {ask("http://"+ipB+"/_bindnet/x", pairing.HeaderRelayTo, fpC, "X-Bindnet-Host", service, pairing.HeaderBound, token), 404},
		"local interno de fora":   {ask("https://" + ipB + "/_bindnet_relay"), 404},
		"sem token":               {ask("https://"+ipB+"/", pairing.HeaderRelayTo, fpC, "X-Bindnet-Host", service), 403},
		"entrada forjada, valida": {ask("https://"+ipB+"/", pairing.HeaderRelayTo, fpC, "X-Bindnet-Host", service, pairing.HeaderBound, token, "X-Bindnet-Entrance", "outra"), 200},
	} {
		if got[0] != got[1] {
			t.Errorf("%s: %d, esperado %d", name, got[0], got[1])
		}
	}
	relayed := []string{pairing.HeaderRelayTo, fpC, "X-Bindnet-Host", service, pairing.HeaderBound, token}
	config.Certificates = []tls.Certificate{thief}
	if status := ask("https://"+ipB+"/", relayed...); status != 403 {
		t.Errorf("token capturado, noutra ligacao: %d", status)
	}
	if status := ask("https://"+ipB+"/", append(relayed, signing.HeaderClientCertificate, "inventado")...); status != 403 {
		t.Errorf("certificado inventado no cabecalho: %d", status)
	}
	config.Certificates, config.MaxVersion = []tls.Certificate{mine}, tls.VersionTLS12
	if response, err := toB.Get("https://" + ipB + "/"); err == nil {
		response.Body.Close()
		t.Error("o canal direto aceitou TLS 1.2")
	}
	config.MaxVersion = 0
	if status := ask("https://" + ipB + "/_bindnet/sealed"); status != 204 {
		t.Errorf("o no nao diz que confere os tokens: %d", status)
	}
	// A outra entrada de B, o gateway publico, nao ve certificados: o token nao vale.
	host = entrances.GatewayDomain
	config.ServerName = host
	if status := ask("https://"+ipB+"/", relayed...); status != 403 {
		t.Errorf("pelo gateway de B, com o token a vista: %d", status)
	}
	if status := ask("https://"+ipB+"/", pairing.HeaderRelayTo, fpC, "X-Bindnet-Host", service); status != 403 {
		t.Errorf("pelo gateway de B, sem token: %d", status)
	}
}

// Uma ligacao aberta (WebSocket) cai quando o acesso e retirado.
func TestEdgeCutsOpenSocket(t *testing.T) {
	r := start(t)
	conn := r.socket(t, service)
	pings(t, conn, 10)
	cut := time.Now()
	r.consent.withdrawn.Store(true)
	r.relay.Recheck(context.Background())
	if _, err := conn.Read(make([]byte, 1)); err == nil {
		t.Fatal("a ligacao continuou aberta")
	}
	t.Logf("cortada em %s", time.Since(cut))
	if response, _ := r.get(t, r.client, "GET", "https://"+service+"/", nil); response.StatusCode != 403 {
		t.Fatalf("pedido novo: %d", response.StatusCode)
	}
}
