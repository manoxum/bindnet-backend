package live_test

import (
	"context"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/meshssh/records"
	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
)

func off(p *records.SSHPeer) { p.Offer, p.Trusted, p.PasswordHash = false, false, "" }

// Cada forma de perder o direito fecha o terminal que ja estava aberto.
func TestOpenTerminalsCloseWithTheRight(t *testing.T) {
	cases := []struct {
		name, reason string
		cut          func(t *testing.T, a, b *bindnet, page *browser, id string)
	}{
		{"sair do painel", "session", func(_ *testing.T, _, _ *bindnet, page *browser, _ string) { page.post("/api/auth/logout", nil, nil) }},
		{"revogar deste lado", "pairing", func(t *testing.T, a, _ *bindnet, _ *browser, id string) { end(t, a, id) }},
		// O dono revoga: o aviso assinado chega a A, ou o corte de B chega primeiro.
		{"revogar do lado do dono", "", func(t *testing.T, _, b *bindnet, _ *browser, id string) { end(t, b, id) }},
		{"retirar o SSH", "lost", func(t *testing.T, _, b *bindnet, _ *browser, id string) { b.offer(t, id, off) }},
		{"trocar a senha do SSH", "lost", func(t *testing.T, _, b *bindnet, _ *browser, id string) { b.offer(t, id, func(*records.SSHPeer) {}) }},
		{"parar de receber", "mode", func(t *testing.T, a, _ *bindnet, _ *browser, _ string) { mode(t, a, "send") }},
		{"parar de enviar", "lost", func(t *testing.T, _, b *bindnet, _ *browser, _ string) { mode(t, b, "receive") }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a, b, id := pair(t)
			page := a.login(t)
			s := page.open(id, nil).ready()
			s.write("echo a$((1+1))\n")
			s.sees("a2")
			started := time.Now()
			c.cut(t, a, b, page, id)
			closed := s.notice(flow.TypeClosed)
			if c.reason != "" && closed.Reason != c.reason {
				t.Errorf("motivo %+v, queria %s", closed, c.reason)
			}
			if took := time.Since(started); took > limit(c.reason) {
				t.Errorf("ainda aberto %s depois", took)
			}
			t.Logf("%s: fechado em %d ms (%s)", c.name, time.Since(started).Milliseconds(), closed.Reason)
		})
	}
}

// limit: revogar corta em menos de 2 s. O modo da malha, aqui escrito direto na
// base, fica ate 2 s em memoria antes de se voltar a ler.
func limit(reason string) time.Duration {
	if reason == "mode" || reason == "lost" {
		return 4 * time.Second
	}
	return 2 * time.Second
}

func end(t *testing.T, b *bindnet, id string) {
	t.Helper()
	if _, err := b.Actions.End(context.Background(), id); err != nil {
		t.Fatal(err)
	}
}

func mode(t *testing.T, b *bindnet, value string) {
	t.Helper()
	if _, err := b.Node.DB.Exec(`INSERT INTO dns_config (key, value) VALUES ('MESH_MODE', $1) ON CONFLICT (key) DO UPDATE SET value = $1`, value); err != nil {
		t.Fatal(err)
	}
}

func (b *bindnet) pending(t *testing.T) int64 {
	t.Helper()
	var id int64
	for range 300 {
		if b.Node.DB.QueryRow(`SELECT id FROM mesh_ssh_requests WHERE state = 'pending' ORDER BY id DESC LIMIT 1`).Scan(&id) == nil {
			return id
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("o pedido nao chegou ao dono")
	return 0
}

// O terminal nao dispensa a aprovacao do dono, tal como o ssh normal.
func TestOwnerStillApproves(t *testing.T) {
	a, b, id := pair(t)
	b.offer(t, id, func(p *records.SSHPeer) { p.Trusted = false })
	page := a.login(t)

	denied := page.open(id, nil)
	if err := b.SSH.DecideSSH(b.pending(t), false); err != nil {
		t.Fatal(err)
	}
	if end := denied.notice(flow.TypeClosed); end.Reason != "refused" || end.Message != "acesso negado pelo dono" {
		t.Errorf("negado: %+v", end)
	}

	approved := page.open(id, nil)
	if err := b.SSH.DecideSSH(b.pending(t), true); err != nil {
		t.Fatal(err)
	}
	approved.ready()

	// Sair do painel enquanto se espera desiste do pedido.
	waiting := page.open(id, nil)
	request := b.pending(t)
	page.post("/api/auth/logout", nil, nil)
	if end := waiting.notice(flow.TypeClosed); end.Reason != "session" {
		t.Errorf("saiu a meio da espera: %+v", end)
	}
	time.Sleep(300 * time.Millisecond)
	if b.SSH.DecideSSH(request, true) == nil {
		t.Error("o pedido abandonado ainda se podia aprovar")
	}
}
