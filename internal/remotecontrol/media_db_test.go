package remotecontrol

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"slices"
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

func TestMediaPerSession(t *testing.T) {
	ctx := context.Background()
	a, b, _, _ := pair(t)
	once(t, a, b)
	if a.throughGateway(ctx, pairID) {
		t.Fatal("por defeito o controle não passa pela internet")
	}
	rules := media.Rules{Services: []string{"network"}, Control: []string{"usb", "gateway"}, Display: []string{"bluetooth"}}
	if _, _, err := a.SetMedia(ctx, pairID, rules); err != nil {
		t.Fatal(err)
	}
	if !a.throughGateway(ctx, pairID) || b.throughGateway(ctx, pairID) {
		t.Fatal("a escolha é de cada nó")
	}
	nodes, err := a.AgentNodes(ctx)
	if err != nil || len(nodes) != 1 || !slices.Equal(nodes[0].ControlMedia, []string{"gateway", "usb"}) || !slices.Equal(nodes[0].DisplayMedia, []string{"bluetooth"}) {
		t.Fatalf("%+v %v", nodes, err)
	}
	if got := node(t, a.Displays()); !slices.Equal(got.Media.Display, []string{"bluetooth"}) {
		t.Fatal(got.Media)
	}
	if _, _, err := a.SetMedia(ctx, pairID, media.Rules{Services: rules.Services, Control: rules.Control}); err == nil {
		t.Fatal("aceitou uma sessão sem nenhum meio")
	}
	// A internet aceite para o ecra nao abre o controle, que ja acabou.
	if _, err := a.End(ctx, pairID); err != nil || a.throughGateway(ctx, pairID) {
		t.Fatal("sem sessão ativa não há gateway", err)
	}
}

type pipeDialer struct{ far chan net.Conn }

func (d pipeDialer) DialPeer(context.Context, pairing.Pairing, string, string) (io.ReadWriteCloser, error) {
	near, far := net.Pipe()
	d.far <- far
	return near, nil
}

// Sem canal direto, o backend liga o agente daqui ao gateway do outro; deixar de
// aceitar a internet corta o que estava aberto.
func TestGatewayCarriesTheAgent(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, b, pa, _ := pair(t)
	pa.gateway = "https://outro.exemplo"
	once(t, a, b)
	rules := media.Default()
	rules.Control = []string{"gateway"}
	if _, _, err := a.SetMedia(ctx, pairID, rules); err != nil {
		t.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	before := agentAddress
	agentAddress = listener.Addr().String()
	defer func() { agentAddress = before }()
	dialer := pipeDialer{make(chan net.Conn, 1)}

	a.SetStatus(json.RawMessage(`{"nodes":{"` + pairID + `":{"connected":true}}}`))
	if len(a.unreached(ctx)) != 0 {
		t.Fatal("com canal direto não se usa a internet")
	}
	a.SetStatus(json.RawMessage(`{"nodes":{"` + pairID + `":{"connected":false}}}`))
	go a.RunGateway(ctx, dialer, 50*time.Millisecond)
	agent, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	far := <-dialer.far
	_ = agent.SetDeadline(time.Now().Add(10 * time.Second))
	head := make([]byte, 21)
	if _, err := io.ReadFull(agent, head); err != nil || string(head[:5]) != gatewayDial {
		t.Fatalf("%q %v", head, err)
	}
	go func() { _, _ = agent.Write([]byte("ola")) }()
	got := make([]byte, 3)
	if _, err := io.ReadFull(far, got); err != nil || string(got) != "ola" {
		t.Fatalf("%q %v", got, err)
	}
	if len(a.unreached(ctx)) != 0 {
		t.Fatal("já há uma ligação aberta")
	}
	rules.Control = []string{"network"}
	if _, _, err := a.SetMedia(ctx, pairID, rules); err != nil {
		t.Fatal(err)
	}
	if _, err := agent.Read(got); err != io.EOF {
		t.Fatalf("devia ter fechado: %v", err)
	}
}
