package api

import (
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"bindnet/backend/internal/folders/relay"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
	"bindnet/backend/internal/pairing/protocol"
)

// A pasta e do celular: quando o computador a abre, o celular sabe-o ao perguntar e
// liga-se para a servir.
func TestAPhoneServesItsOwnFolder(t *testing.T) {
	r := ready(t)
	run(t, r.a.db, `UPDATE mesh_pairings SET mobile = true`)
	run(t, r.a.db, `UPDATE mesh_folders SET direction = 'in', linked = true`)
	phone := pairing.Pairing{ID: pairID, SharedKey: sharedKey}
	come := func() (io.ReadWriteCloser, int) {
		conn, err := net.Dial("tcp", r.plain.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		served, err := protocol.UpgradeOver(t.Context(), conn, phone, "/folder/"+shareID, relay.Upgrade, 5*time.Second)
		if err != nil {
			return nil, pairing.PeerStatus(err)
		}
		return served, http.StatusSwitchingProtocols
	}
	r.agent.Media.Store(bit(media.P2P))
	if _, got := come(); got != http.StatusConflict {
		t.Fatal("ninguem chamou:", got)
	}

	type result struct {
		ticket string
		err    error
	}
	open := func() chan result {
		done := make(chan result, 1)
		go func() {
			ticket, err := r.a.folders.Connect(t.Context(), shareID)
			done <- result{ticket, err}
		}()
		if calls := r.a.folders.WaitPhone(t.Context(), pairID); len(calls) != 1 || calls[0] != shareID {
			t.Fatal("chamadas:", calls)
		}
		return done
	}
	done := open()
	served, got := come()
	if got != http.StatusSwitchingProtocols {
		t.Fatal(got)
	}
	go func() { _, _ = io.Copy(served, served) }()
	opened := <-done
	if opened.err != nil {
		t.Fatal(opened.err)
	}
	conn := attach(t, r.a.web.Listener.Addr().String(), opened.ticket)
	_, _ = io.WriteString(conn, "ola")
	back := make([]byte, 3)
	if _, err := io.ReadFull(conn, back); err != nil || string(back) != "ola" {
		t.Fatal(string(back), err)
	}
	// Encerrar corta logo, a meio.
	if _, err := r.a.folders.End(t.Context(), shareID); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := conn.Read(back); err == nil {
		t.Fatal("a ligacao continuou")
	}
	if _, got := come(); got != http.StatusGone {
		t.Fatal("depois de encerrada:", got)
	}

	// Pelo gateway, so com o dono a deixar.
	run(t, r.a.db, `UPDATE mesh_folders SET state = 'active'`)
	r.agent.Media.Store(bit(media.Gateway))
	done = open()
	if _, got := come(); got != http.StatusMisdirectedRequest {
		t.Fatal("gateway fechado:", got)
	}
	run(t, r.a.db, `UPDATE mesh_folders SET gateway = true`)
	served, got = come()
	if opened = <-done; got != http.StatusSwitchingProtocols || opened.err != nil {
		t.Fatal(got, opened.err)
	}
	served.Close()
}
