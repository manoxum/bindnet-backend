package nat

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/agentlink"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/reverse"
)

// Com um NAT pelo meio, cada um pode pedir o emparelhamento e usar os servicos do outro;
// revogado, acabam os caminhos.
func TestTwoNodesWithANATBetweenThem(t *testing.T) {
	for _, asker := range []string{"a", "b", "b sem anuncio"} {
		t.Run("pede "+asker, func(t *testing.T) {
			ctx := context.Background()
			a, b := apart(t, !strings.Contains(asker, "sem"))
			from, to, address, offered, wanted := a, b, reverse.Channel(back), "flowcore.a.bnet.com", "app.b.bnet.com"
			if asker != "a" {
				from, to, address, offered, wanted = b, a, "127.0.0.1:8531", wanted, offered
			}
			id := agree(t, from, to, address, offered, wanted)
			pa, pb := state(t, a, id), state(t, b, id)
			until(t, "b nao abriu ligacoes ate a", func() bool { return a.Node.Ways.Reverse.Within(id, time.Second) })

			if status := ask(t, a, pa, "app.b.bnet.com"); status != http.StatusOK || b.medium != media.Network {
				t.Fatal("a nao usa o servico de b", status, b.medium)
			}
			if status := ask(t, a, pa, "outro.b.bnet.com"); status != http.StatusForbidden {
				t.Fatal("a usou um servico que b nao ofereceu", status)
			}
			if status := ask(t, b, pb, "flowcore.a.bnet.com"); status != http.StatusOK {
				t.Fatal("b deixou de usar o servico de a", status)
			}
			// A ponte do ecra e do controlo usa a mesma ligacao: b atende um pedido de upgrade de a.
			b.routes.HandleFunc("GET /api/mesh/pairing/{id}/ensaio", func(w http.ResponseWriter, r *http.Request) {
				if _, err := b.Node.SignedLive(r, r.PathValue("id"), nil); err != nil {
					w.WriteHeader(http.StatusUnauthorized)
					return
				}
				stream, err := agentlink.Switch(w)
				if err != nil {
					return
				}
				defer stream.Close()
				_, _ = io.Copy(stream, stream)
			})
			stream, err := a.Node.Ways.Upgrade(ctx, pa, "/ensaio", agentlink.Upgrade, 5*time.Second)
			if err != nil {
				t.Fatal("a nao abriu a ponte ate b:", err)
			}
			echo := make([]byte, 3)
			if _, err := stream.Write([]byte("ola")); err != nil {
				t.Fatal(err)
			}
			if _, err := io.ReadFull(stream, echo); err != nil || string(echo) != "ola" {
				t.Fatal("a ponte nao leva os bytes:", string(echo), err)
			}
			stream.Close()

			a.Reconciler.SyncOnce(ctx)
			if a.Node.Reach.IsFailing(id) || state(t, a, id).LastError != "" {
				t.Fatal("a sincronizacao de a falhou:", state(t, a, id).LastError)
			}
			channels, err := a.Actions.ProbeChannels(ctx, id)
			if err != nil || !channels[0].Working || channels[0].Channel != reverse.Channel(back) {
				t.Fatalf("%+v %v", channels, err)
			}

			if _, err := a.Actions.End(ctx, id); err != nil {
				t.Fatal(err)
			}
			until(t, "as ligacoes de quem foi revogado ficaram", func() bool { return !a.Node.Ways.Reverse.Within(id, time.Hour) })
			if got := state(t, b, id).State; got != model.StateRevokedRemote {
				t.Fatal("b nao soube da revogacao", got)
			}
			request, _ := http.NewRequestWithContext(ctx, "GET", "https://x/", nil)
			if response, err := a.Node.Carry(pa, "app.b.bnet.com", request); err == nil && response.StatusCode == http.StatusOK {
				t.Fatal("o servico continuou aberto depois da revogacao")
			}
		})
	}
}

// Quem se anuncia nao prova nada: nao ganha acesso, nem o lugar de um no ja emparelhado.
func TestAnAnnouncementGivesNothing(t *testing.T) {
	a, _ := apart(t, true)
	link := a.Node.Ways.Reverse.At(reverse.Channel(back))
	for _, path := range []string{"GET /_bindnet/pairing/authorize", "GET /", "POST /_bindnet/pairing/11111111-2222-4333-8444-555555555555/changed",
		"GET /_bindnet/pairing/../../api/settings", "GET /api/mesh/pairings", "GET /_bindnet/pairing/11111111-2222-4333-8444-555555555555/reverse"} {
		method, target, _ := strings.Cut(path, " ")
		request, _ := http.NewRequest(method, "http://"+strings.TrimSuffix(reverse.Channel(back), ":8531")+":1"+target, nil)
		response, err := link.RoundTrip(request)
		if err != nil {
			t.Fatal(path, err)
		}
		_, _ = io.Copy(io.Discard, response.Body)
		response.Body.Close()
		if response.StatusCode != http.StatusNotFound {
			t.Error("o anuncio abriu", path, response.StatusCode)
		}
	}
	// Sem assinatura nao se deixa nenhuma ligacao em espera.
	if status := upgrade(t, a, "/11111111-2222-4333-8444-555555555555/reverse", "bindnet-reverse"); status != http.StatusUnauthorized {
		t.Fatal(status)
	}
	// Com a localizacao desligada, nem se diz que aqui ha um Bindnet.
	if _, err := a.Node.DB.Exec(`INSERT INTO dns_config (key, value) VALUES ('DISCOVER_VISIBLE', 'false') ON CONFLICT (key) DO UPDATE SET value = 'false'`); err != nil {
		t.Fatal(err)
	}
	defer a.Node.DB.Exec(`DELETE FROM dns_config WHERE key = 'DISCOVER_VISIBLE'`)
	if status := upgrade(t, a, "/announce", "bindnet-announce"); status != http.StatusNotFound {
		t.Fatal(status)
	}
}

func upgrade(t *testing.T, s *side, path, name string) int {
	conn, err := net.Dial("tcp", s.plain.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	request, _ := http.NewRequest("GET", "http://x/_bindnet/pairing"+path, nil)
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", name)
	_ = request.Write(conn)
	response, err := http.ReadResponse(bufio.NewReader(conn), request)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode
}
