package api

import (
	"context"
	"database/sql"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"bindnet/backend/internal/folders"
	"bindnet/backend/internal/pairing"
	"bindnet/backend/internal/pairing/media"
)

// ready poe as duas bases com o mesmo emparelhamento e a pasta ja aceite.
func ready(t *testing.T) *rig {
	r := newRig(t)
	for db, direction := range map[*sql.DB]string{r.a.db: "out", r.b.db: "in"} {
		run(t, db, `INSERT INTO mesh_folders (id, pairing_id, direction, name, state) VALUES ($1, $2::uuid, $3, 'Fotos', 'active')`, shareID, pairID, direction)
	}
	return r
}

func (r *rig) gateway(t *testing.T, a, b bool) {
	run(t, r.a.db, `UPDATE mesh_folders SET gateway = $1`, a)
	run(t, r.b.db, `UPDATE mesh_folders SET gateway = $1`, b)
}

// connect abre a pasta em B e devolve a ligacao, ja com um eco do outro lado.
func (r *rig) connect(t *testing.T) (net.Conn, error) {
	t.Helper()
	ticket, err := r.b.folders.Connect(context.Background(), shareID)
	if err != nil {
		return nil, err
	}
	conn := attach(t, r.b.web.Listener.Addr().String(), ticket)
	_, _ = io.WriteString(conn, "ola")
	got := make([]byte, 3)
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "ola" {
		t.Fatal(string(got), err)
	}
	return conn, nil
}

func (r *rig) refused(t *testing.T, why string, statuses ...int) {
	t.Helper()
	conn, err := r.connect(t)
	if err == nil {
		conn.Close()
		t.Fatalf("%s: a pasta abriu (por %v)", why, r.last.Load())
	}
	for _, status := range statuses {
		if folders.StatusOf(err) == status || pairing.PeerStatus(err) == status {
			return
		}
	}
	t.Fatalf("%s: %v", why, err)
}

func closed(conn net.Conn) bool {
	_ = conn.SetReadDeadline(time.Now().Add(4 * time.Second))
	_, err := conn.Read(make([]byte, 1))
	timeout, ok := err.(net.Error)
	return err != nil && !(ok && timeout.Timeout())
}

// Do pedido do programa ao outro programa, com o DialAny e o meio verdadeiros.
func TestAFolderByEachPath(t *testing.T) {
	r := ready(t)
	for _, c := range []struct {
		name            string
		channels        string // de A, como B os conhece
		online          bool
		gatewayA, wantB bool
		medium          string
	}{
		{"rede local", "{192.0.2.7:8531}", false, false, false, "direct"},
		{"rede local morta, internet direta", "{203.0.113.1:8531,203.0.113.2:8531}", true, false, false, "p2p"},
		{"internet direta", "{}", true, false, false, "p2p"},
		{"gateway", "{https://example.com}", false, true, true, "gateway"},
	} {
		r.online(c.online)
		r.gateway(t, c.gatewayA, c.wantB)
		run(t, r.b.db, `UPDATE mesh_pairings SET channels = $1::text[]`, c.channels)
		r.last.Store("")
		conn, err := r.connect(t)
		if err != nil || r.last.Load() != c.medium {
			t.Fatalf("%s: %v (chegou por %v)", c.name, err, r.last.Load())
		}
		conn.Close()
	}
	// O dono fechou o gateway, e B ainda nao o sabe.
	r.gateway(t, false, true)
	r.refused(t, "gateway fechado", http.StatusMisdirectedRequest)
	r.gateway(t, false, false)
	r.last.Store("")
	r.refused(t, "sem gateway nem caminho direto", http.StatusBadGateway)
	if r.last.Load() != "" {
		t.Fatal("bateu ao gateway sem o dono o deixar")
	}
}

func TestWithdrawingTheDirectInternetOnEachSide(t *testing.T) {
	r := ready(t)
	r.online(true)
	run(t, r.b.db, `UPDATE mesh_pairings SET channels = '{}'`)
	without := media.Rules{Services: []string{media.Network, media.USB, media.Gateway}, Control: media.Default().Control, Display: media.Default().Display}
	for name, side := range map[string]*side{"dono": r.a, "quem usa": r.b} {
		conn, err := r.connect(t)
		if err != nil {
			t.Fatal(name, err)
		}
		r.accept(t, side, without)
		if side == r.a && !closed(conn) {
			t.Fatal("a pasta continuou aberta depois de o dono retirar o meio")
		}
		conn.Close()
		r.refused(t, name, http.StatusMisdirectedRequest, http.StatusBadGateway)
		r.accept(t, side, media.Default())
	}
}
