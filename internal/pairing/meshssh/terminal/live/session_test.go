package live_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ostafen/clover"

	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
)

func TestTerminalFromPanelToHost(t *testing.T) {
	a, b, id := pair(t)
	s := a.login(t).open(id, nil).ready()
	s.write("echo \"$USER:$TERM\" $(stty size) maçã-$((20+3))\n")
	s.sees("ana:xterm-256color 24 80 maçã-23")
	s.control(flow.Request{Type: flow.TypeResize, Columns: 132, Rows: 43})
	s.write("sleep 0.2; echo tamanho $(stty size)\n")
	s.sees("tamanho 43 132")
	s.write("segredo-escrito\x7f\n") // tambem confere que nada disto vai para a auditoria
	s.write("exit 3\n")
	if end := s.notice(flow.TypeClosed); end.Reason != "ended" {
		t.Errorf("fim: %+v", end)
	}
	events := auditTrail(t, a)
	for _, want := range []string{"mesh_terminal_opened", "mesh_terminal_closed", "peer", "account:bn-a", "address:127.0.0.1", "seconds:", "reason:ended"} {
		if !strings.Contains(events, want) {
			t.Errorf("a auditoria nao diz %s: %s", want, events)
		}
	}
	for _, secret := range []string{"segredo", "maçã", sshPassword, panelPassword} {
		if strings.Contains(events+auditTrail(t, b), secret) {
			t.Errorf("a auditoria guarda %q", secret)
		}
	}
}

func auditTrail(t *testing.T, b *bindnet) string {
	t.Helper()
	var docs []*clover.Document
	docs, err := b.audit.DB().Query("audit_log").FindAll()
	if err != nil {
		t.Fatal(err)
	}
	var all strings.Builder
	for _, doc := range docs {
		fmt.Fprintf(&all, "%v %v %v\n", doc.Get("type"), doc.Get("username"), doc.Get("details"))
	}
	return all.String()
}

func TestTerminalRefusals(t *testing.T) {
	a, b, id := pair(t)
	page := a.login(t)
	wrong := page.open(id, func(r *flow.Request) { r.Password = "errada" })
	if end := wrong.notice(flow.TypeClosed); end.Reason != "credentials" {
		t.Errorf("senha errada: %+v", end)
	}
	b.offer(t, id, off)
	if end := page.open(id, nil).notice(flow.TypeClosed); end.Reason != "refused" || !strings.Contains(end.Message, "não está oferecido") {
		t.Errorf("SSH desligado: %+v", end)
	}
}
