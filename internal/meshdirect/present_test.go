package meshdirect

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing"
)

// So se procura o outro no quando alguem quer os servicos dele; sem gateway
// proprio procura-se sempre, porque ele nao tem como chamar.
func TestWhoIntroducesWhom(t *testing.T) {
	r, ctx := start(t, nil), context.Background()
	r.known.pair.PeerGateway = "https://ana.example.org" // e por ele que os agentes se apresentam
	look := func() int32 {
		before := r.known.dialed.Load()
		r.look(ctx, map[string]attempt{})
		time.Sleep(50 * time.Millisecond)
		return r.known.dialed.Load() - before
	}
	r.status.Store(`{"services":{}}`)
	if look() != 0 {
		t.Fatal("ninguem pediu nada")
	}
	r.callable = func(context.Context) bool { return false }
	if look() != 1 {
		t.Fatal("sem gateway proprio tem de se apresentar")
	}
	r.callable = func(context.Context) bool { return true }
	if r.Available(ctx, r.known.pair) || look() != 1 {
		t.Fatal("alguem quer os servicos")
	}
	r.status.Store(online)
	if !r.Available(ctx, r.known.pair) || look() != 0 {
		t.Fatal("ja ha canal direto")
	}
	r.status.Store("")
	if look() != 0 {
		t.Fatal("sem agente nao ha quem apresentar")
	}
	r.status.Store(`{"services":{}}`)
	r.known.accepted.Store(false)
	if r.Forget(); look() != 0 {
		t.Fatal("deixou de ser aceite")
	}
}

func TestTriesSpaceOut(t *testing.T) {
	now := time.Now()
	for misses, minutes := range []int{0, 1, 2, 4, 8, 8} {
		a := attempt{now, misses}
		if misses == 0 {
			a.at = time.Time{}
		}
		if wait := time.Duration(minutes) * time.Minute; !a.due(now.Add(wait)) || misses > 0 && a.due(now.Add(wait-time.Second)) {
			t.Error(misses, minutes)
		}
	}
}

// O outro no apresenta-se: so assinado, com o meio aceite, e sai mal deixe de o ser.
func TestTheIntroductionIsCheckedAndCut(t *testing.T) {
	r := start(t, nil)
	r.status.Store(`{"services":{}}`)
	agent, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer agent.Close()
	agentlink.Address = agent.Addr().String()
	mux := http.NewServeMux()
	r.RegisterRoutes(mux)
	server := httptest.NewServer(mux)
	defer server.Close()
	ask := func(signature string) *http.Response {
		request, _ := http.NewRequest("GET", server.URL+"/api/mesh/pairing/"+pairID+introduce, nil)
		request.Header.Set(pairing.HeaderSignature, signature)
		request.Header.Set("Connection", "Upgrade")
		request.Header.Set("Upgrade", agentlink.Upgrade)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return response
	}
	if got := ask("ma").StatusCode; got != http.StatusUnauthorized {
		t.Fatal(got)
	}
	r.known.accepted.Store(false)
	r.Forget()
	if got := ask("boa").StatusCode; got != http.StatusForbidden {
		t.Fatal(got)
	}
	r.known.accepted.Store(true)
	r.Forget()
	response := ask("boa")
	if response.StatusCode != http.StatusSwitchingProtocols {
		t.Fatal(response.StatusCode)
	}
	conn, _ := agent.Accept()
	head := make([]byte, len(agentlink.Answer))
	if _, err := io.ReadFull(conn, head); err != nil || string(head) != agentlink.Answer {
		t.Fatalf("%q %v", head, err)
	}
	_, _ = conn.Write([]byte("ola"))
	got := make([]byte, 3)
	if _, err := io.ReadFull(response.Body, got); err != nil || string(got) != "ola" {
		t.Fatal(string(got), err)
	}
	r.known.accepted.Store(false)
	r.Forget()
	_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Read(got); err != io.EOF {
		t.Fatal("devia ter fechado", err)
	}
}
