package meshrelay

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/store"
)

const quick = 3 * time.Second

// Anunciar e usar: so aparece a A depois de B escolher, chega a C com o caminho
// intacto e C sabe por quem e a favor de quem.
func TestAnnounceAndUse(t *testing.T) {
	n := three(t)
	if n.used(t) != "" || n.status(t) != http.StatusForbidden {
		t.Fatal("A ve ou usa o servico sem B o ter escolhido")
	}
	n.repass(t)
	within(t, quick, "A saber da rota", func() bool { return n.used(t) == n.ab })
	response, err := n.request(t, func(r *http.Request) {
		r.Header.Set("X-Bindnet-Extra", "x")
		r.Header.Set("Authorization", "Bearer do-servico")
	})
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if body, _ := io.ReadAll(response.Body); response.StatusCode != http.StatusOK || string(body) != "ola de C" {
		t.Fatalf("%d %q", response.StatusCode, body)
	}
	if n.path != "/a%2Fb//c?x=1" {
		t.Fatalf("o caminho mudou: %s", n.path)
	}
	if n.seen.Get(pairing.HeaderRelayFor) != fpA || n.seen.Get("X-Bindnet-Extra") != "" || n.seen.Get(pairing.HeaderRelayTo)+n.seen.Get(pairing.HeaderToken) != "" || n.seen.Get("Authorization") == "" {
		t.Fatalf("cabecalhos que chegaram a C: %v", n.seen)
	}
	within(t, quick, "C saber a quem e repassado", func() bool {
		targets, err := n.c.Relay.Targets(context.Background())
		return err == nil && len(targets) == 1 && targets[0].Fingerprint == fpA && targets[0].Via.PeerFingerprint == fpB
	})
	targets, _ := n.c.Relay.Targets(context.Background())
	if use := n.c.Gate.Relayed.Of(targets[0].Via.ID, service, fpA); use.Requests != 1 {
		t.Fatalf("C contou %d acessos", use.Requests)
	}
	if use := n.b.relay.Usage(n.ab, service); use.Requests != 1 || use.Active != 0 {
		t.Fatalf("B contou %+v", use)
	}
}

// Retirar em cada ponto: um pedido em curso cai e um novo e recusado, mesmo com
// A inacessivel (a API de A nunca e precisa para isso).
func TestWithdrawCutsAtEachPoint(t *testing.T) {
	ctx := context.Background()
	for name, withdraw := range map[string]func(*testing.T, *nodes) error{
		"C tira a marca": func(t *testing.T, n *nodes) error { n.offer(t, nil); return nil },
		"C tira a oferta": func(_ *testing.T, n *nodes) error {
			_, err := n.c.Actions.UpdateOffer(ctx, n.bc, nil, nil, false, nil, nil, nil)
			return err
		},
		"C termina com B":        func(_ *testing.T, n *nodes) error { _, err := n.c.Actions.End(ctx, n.bc); return err },
		"B para o repasse":       func(_ *testing.T, n *nodes) error { return n.b.Relay.Stop(ctx, n.ab, service) },
		"B termina com A":        func(_ *testing.T, n *nodes) error { _, err := n.b.Actions.End(ctx, n.ab); return err },
		"B termina com C":        func(_ *testing.T, n *nodes) error { _, err := n.b.Actions.End(ctx, n.bc); return err },
		"C fica sem falar com B": func(_ *testing.T, n *nodes) error { return expireAtOwner(n) },
	} {
		t.Run(name, func(t *testing.T) {
			n := three(t)
			started := make(chan struct{}, 1)
			n.c.origin = func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				w.(http.Flusher).Flush()
				started <- struct{}{}
				<-r.Context().Done()
			}
			n.repass(t)
			within(t, quick, "A saber da rota", func() bool { return n.used(t) == n.ab })
			response, err := n.request(t)
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			<-started
			n.a.Node.PanelPort = "1" // A deixa de responder e de perguntar
			n.b.channels(t, n.ab, "127.0.1.9:443")
			closed := make(chan struct{})
			go func() { io.Copy(io.Discard, response.Body); close(closed) }()
			start := time.Now()
			if err := withdraw(t, n); err != nil {
				t.Fatal(err)
			}
			select {
			case <-closed:
				t.Logf("ligacao aberta cortada em %s", time.Since(start).Round(time.Millisecond))
			case <-time.After(quick):
				t.Fatal("a ligacao aberta continuou")
			}
			if status := n.status(t); status != http.StatusForbidden {
				t.Fatalf("um pedido novo passou: %d", status)
			}
		})
	}
}

// expireAtOwner acaba a validade do lado de B sem nenhum aviso: e o ciclo de B
// que tem de o apanhar.
func expireAtOwner(n *nodes) error {
	p, err := store.Get(context.Background(), n.b.Node.DB, n.bc)
	if err != nil {
		return err
	}
	soon := time.Now().Add(300 * time.Millisecond)
	p.ExpiresAt = &soon
	if err := store.Save(context.Background(), n.b.Node.DB, p); err != nil {
		return err
	}
	n.b.Node.Auth.Clear()
	ctx, cancel := context.WithTimeout(context.Background(), quick)
	time.AfterFunc(quick, cancel)
	go n.b.relay.Run(ctx, 200*time.Millisecond)
	return nil
}
