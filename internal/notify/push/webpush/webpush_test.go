package webpush

import (
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/notify/push/pushtest"
)

func raw(t *testing.T, value string) []byte {
	t.Helper()
	data, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// RFC 8291, seccao 5 e apendice A.
func TestSealMatchesRFC8291(t *testing.T) {
	server, err := ecdh.P256().NewPrivateKey(raw(t, "yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if err != nil {
		t.Fatal(err)
	}
	sub := Subscription{
		P256dh: raw(t, "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4"),
		Auth:   raw(t, "BTBZMqHH6r4Tts7J_aSIgg"),
	}
	text := []byte("When I grow up, I want to be a watermelon")
	body, err := seal(sub, text, server, raw(t, "DGv6ra1nlYgDCS1FRnbzlw"), len(text)+1)
	if err != nil {
		t.Fatal(err)
	}
	want := "DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27mlmlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPTpK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN"
	if got := base64.RawURLEncoding.EncodeToString(body); got != want {
		t.Fatalf("corpo diferente do RFC:\n%s\n%s", got, want)
	}
}

func fixture(t *testing.T) (*pushtest.Service, *Client, Subscription) {
	t.Helper()
	service := pushtest.New(t)
	_, secret, err := NewKey()
	if err != nil {
		t.Fatal(err)
	}
	key, err := LoadKey(secret)
	if err != nil {
		t.Fatal(err)
	}
	sub := Subscription{Endpoint: service.URL + "/x", P256dh: service.Browser.PublicKey().Bytes(), Auth: service.Auth}
	return service, NewTestClient(key, "https://painel.example", service.Client()), sub
}

func TestSendReachesTheBrowser(t *testing.T) {
	service, client, sub := fixture(t)
	if err := client.Send(context.Background(), sub, []byte("ola"), time.Hour, true); err != nil {
		t.Fatal(err)
	}
	got := <-service.Messages
	if string(got.Body) != "ola" || got.TTL != "3600" || got.Urgency != "high" || got.Claims["sub"] != "https://painel.example" {
		t.Fatalf("chegou %+v", got)
	}
	if err := client.Send(context.Background(), sub, make([]byte, paddedSize), time.Hour, false); err == nil {
		t.Fatal("uma mensagem grande demais tem de ser recusada")
	}
}

func TestSendReadsTheAnswer(t *testing.T) {
	service, client, sub := fixture(t)
	send := func() error { return client.Send(context.Background(), sub, []byte("x"), time.Hour, false) }
	for _, status := range []int{404, 410} {
		service.Answer(status, nil)
		if err := send(); !errors.Is(err, ErrGone) {
			t.Fatalf("%d: %v", status, err)
		}
	}
	var temporary *Temporary
	service.Answer(429, http.Header{"Retry-After": {"120"}})
	if err := send(); !errors.As(err, &temporary) || temporary.After != 2*time.Minute {
		t.Fatalf("429: %v", err)
	}
	service.Answer(400, nil)
	if err := send(); err == nil || errors.As(err, &temporary) || errors.Is(err, ErrGone) {
		t.Fatalf("400: %v", err)
	}
	service.Close()
	if err := send(); !errors.As(err, &temporary) || strings.Contains(err.Error(), "127.0.0.1") {
		t.Fatalf("sem servico: %v", err)
	}
}

func TestOnlyPublicAddresses(t *testing.T) {
	service, client, sub := fixture(t)
	client.http = publicHTTP()
	if err := client.Send(context.Background(), sub, []byte("x"), time.Hour, false); !errors.Is(err, errAddress) || service.Hits() != 0 {
		t.Fatalf("o cliente real nao pode ligar a 127.0.0.1: %v", err)
	}
	for _, ip := range []string{"127.0.0.1", "10.91.0.1", "192.168.1.1", "172.16.0.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "224.0.0.1",
		"255.255.255.255", "198.18.0.1", "::1", "::", "fe80::1", "fd00::1", "::ffff:10.0.0.1", "64:ff9b::a00:1", "2002:a00:1::", "2001:0:1::1", "ff02::1"} {
		if isPublic(netip.MustParseAddr(ip)) {
			t.Errorf("%s nao e publico", ip)
		}
	}
	for _, ip := range []string{"8.8.8.8", "142.250.1.1", "2a00:1450:4001::1", "2001:4860:4860::8888"} {
		if !isPublic(netip.MustParseAddr(ip)) {
			t.Errorf("%s e publico", ip)
		}
	}
	if publicOnly("tcp", "8.8.8.8:80", nil) == nil {
		t.Error("so a porta 443")
	}
}

func TestCheckSubscription(t *testing.T) {
	_, _, good := fixture(t)
	good.Endpoint = "https://push.example.com/send/abc"
	if err := good.Check(); err != nil {
		t.Fatal(err)
	}
	for _, endpoint := range []string{"", "http://push.example.com/x", "https://127.0.0.1/x", "https://[::1]/x", "https://localhost/x", "https://push.example.com:8443/x",
		"https://a:b@push.example.com/x", "ftp://push.example.com", "https://push.example.com/" + strings.Repeat("a", maxEndpoint), "https://%zz"} {
		bad := good
		bad.Endpoint = endpoint
		if bad.Check() == nil {
			t.Errorf("%.60q devia ser recusado", endpoint)
		}
	}
	short, off := good, good
	short.Auth = good.Auth[:8]
	off.P256dh = append([]byte{4}, make([]byte, 64)...)
	if short.Check() == nil || off.Check() == nil {
		t.Error("chaves partidas aceites")
	}
}
