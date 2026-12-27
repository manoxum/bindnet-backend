package live_test

import (
	"net/http"
	"strings"
	"testing"

	"bindnet/backend/internal/pairing/meshssh/records"
	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
)

func newGatewayKey(t *testing.T, b *bindnet) {
	t.Helper()
	key, _ := records.NewKeyPEM()
	if _, err := b.Node.DB.Exec(`UPDATE mesh_ssh_gateway SET host_key = $1`, key); err != nil {
		t.Fatal(err)
	}
}

// Mesmo assinada pelo outro no, uma chave nova so passa quando o dono esquece a
// antiga, com a senha do painel.
func TestChangedPeerKeyIsRefused(t *testing.T) {
	a, b, id := pair(t)
	page := a.login(t)
	page.open(id, nil).ready()
	newGatewayKey(t, b)
	end := page.open(id, nil).notice(flow.TypeClosed)
	if end.Reason != "hostkey_changed" || !strings.HasPrefix(end.Known, "SHA256:") || !strings.HasPrefix(end.Seen, "SHA256:") || end.Known == end.Seen {
		t.Fatalf("chave mudada: %+v", end)
	}
	forget := map[string]string{"pairingId": id, "side": "peer", "password": "errada"}
	if response, _ := page.post("/api/mesh/ssh/host-keys/forget", forget, nil); response.StatusCode != http.StatusForbidden {
		t.Errorf("esqueceu sem a senha: %d", response.StatusCode)
	}
	forget["password"] = panelPassword
	if response, text := page.post("/api/mesh/ssh/host-keys/forget", forget, nil); response.StatusCode != http.StatusNoContent {
		t.Fatalf("esquecer: %d %s", response.StatusCode, text)
	}
	page.open(id, nil).ready()
}

// Um no antigo nao assina a chave: a pessoa confirma a impressao digital.
func TestOldPeerNeedsConfirmation(t *testing.T) {
	a, b, id := pair(t)
	page := a.login(t)
	b.rewrite(t, func(answer string) string { return dropHeader(answer, "X-Bindnet-Ssh-Host-Key") })
	first := page.open(id, nil).notice(flow.TypeClosed)
	if first.Reason != "hostkey_unknown" || first.Seen == "" {
		t.Fatalf("no antigo: %+v", first)
	}
	if again := page.open(id, func(r *flow.Request) { r.TrustKey = "SHA256:outra" }).notice(flow.TypeClosed); again.Reason != "hostkey_unknown" {
		t.Fatalf("confirmou outra chave: %+v", again)
	}
	page.open(id, func(r *flow.Request) { r.TrustKey = first.Seen }).ready()
	page.open(id, nil).ready() // ja guardada
}

func TestTamperedAnnouncementIsRefused(t *testing.T) {
	a, b, id := pair(t)
	b.rewrite(t, func(answer string) string {
		return strings.Replace(answer, "X-Bindnet-Ssh-Host-Key-Signature: ", "X-Bindnet-Ssh-Host-Key-Signature: 0", 1)
	})
	if end := a.login(t).open(id, nil).notice(flow.TypeClosed); end.Reason != "refused" || !strings.Contains(end.Message, "assinada") {
		t.Errorf("assinatura mexida: %+v", end)
	}
}

// O sshd do computador do dono tambem tem a chave guardada.
func TestChangedHostKeyIsRefusedByTheOwner(t *testing.T) {
	a, b, id := pair(t)
	page := a.login(t)
	page.open(id, nil).ready()
	other, _ := records.NewKeyPEM()
	_, wrong, _ := strings.Cut(fingerprintable(t, other), " ")
	if _, err := b.Node.DB.Exec(`UPDATE mesh_ssh_host_keys SET host_key = $1 WHERE side = 'host'`, wrong); err != nil {
		t.Fatal(err)
	}
	if end := page.open(id, nil).notice(flow.TypeClosed); end.Reason != "refused" || !strings.Contains(end.Message, "mudou de chave") {
		t.Errorf("sshd com outra chave: %+v", end)
	}
	if response, text := b.login(t).post("/api/mesh/ssh/host-keys/forget", map[string]string{"pairingId": id, "side": "host", "password": panelPassword}, nil); response.StatusCode != http.StatusNoContent {
		t.Fatalf("esquecer no dono: %d %s", response.StatusCode, text)
	}
	page.open(id, nil).ready()
}
