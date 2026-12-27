package folders

import (
	"bufio"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"bindnet/backend/internal/folders/relay"
	"bindnet/backend/internal/pairing"
)

const (
	pairID  = "11111111-2222-4333-8444-555555555555"
	shareID = "0123456789abcdef0123456789abcdef"
)

// node e um no com a sua base e o seu servidor; other e o outro.
type node struct {
	*Service
	other   *node
	web     *httptest.Server
	offline bool
	blocked bool // o dono deixou de aceitar este meio
}

func (n *node) pairing() pairing.Pairing {
	return pairing.Pairing{ID: pairID, State: pairing.StateActive, PeerName: "outro", SharedKey: strings.Repeat("ab", 32), Role: pairing.RoleIssuer}
}
func (n *node) LiveByID(_ context.Context, id string) (pairing.Pairing, error) {
	return n.pairing(), nil
}
func (n *node) List(context.Context) ([]pairing.Public, error) {
	return []pairing.Public{n.pairing().Public(time.Now())}, nil
}
func (n *node) AcceptsMedium(context.Context, string, string) bool { return !n.blocked }
func (n *node) Directions(context.Context) (bool, bool)            { return true, true }
func (n *node) Notify(string, string, bool)                        {}
func (n *node) CallPeer(ctx context.Context, p pairing.Pairing, _, _ string, body, _ any) error {
	if n.offline {
		return context.DeadlineExceeded
	}
	raw, _ := json.Marshal(body)
	var m message
	_ = json.Unmarshal(raw, &m)
	return n.other.receive(ctx, p, m)
}
func (n *node) DialAny(_ context.Context, _ pairing.Pairing, suffix, _ string, _ time.Duration) (io.ReadWriteCloser, error) {
	return upgrade(n.other.web.URL + "/peer" + suffix)
}

func upgrade(url string) (io.ReadWriteCloser, error) {
	host, path, _ := strings.Cut(strings.TrimPrefix(url, "http://"), "/")
	conn, err := net.Dial("tcp", host)
	if err != nil {
		return nil, err
	}
	_, _ = io.WriteString(conn, "GET /"+path+" HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: "+relay.Upgrade+"\r\n\r\n")
	reader := bufio.NewReader(conn)
	answer, err := http.ReadResponse(reader, nil)
	if err != nil {
		return nil, err
	}
	if answer.StatusCode != http.StatusSwitchingProtocols {
		text, _ := io.ReadAll(answer.Body)
		return nil, refusal{answer.StatusCode, string(text)}
	}
	return struct {
		io.Reader
		io.WriteCloser
	}{reader, conn}, nil
}

func nodes(t *testing.T) (a, b *node) {
	made := []*node{}
	for _, variable := range []string{"BINDNET_TEST_DATABASE_URL_A", "BINDNET_TEST_DATABASE_URL_B"} {
		if os.Getenv(variable) == "" {
			t.Skip(variable + " nao definido")
		}
		db, err := sql.Open("pgx", os.Getenv(variable))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.Close() })
		for _, q := range []string{`DELETE FROM mesh_pairings`, `INSERT INTO mesh_pairings (id, role, state, peer_fingerprint, peer_name) VALUES ('` + pairID + `', 'issuer', 'active', 'cccccccccccccccc', 'outro')`} {
			if _, err := db.Exec(q); err != nil {
				t.Fatal(err)
			}
		}
		n := &node{}
		n.Service = NewService(db, n)
		mux := http.NewServeMux()
		mux.HandleFunc("GET /peer/{id}/folder/{share}", func(w http.ResponseWriter, r *http.Request) {
			n.serve(w, r, &relay.Stream{Folder: r.PathValue("share"), Pairing: r.PathValue("id"), Medium: "network", Incoming: true})
		})
		mux.HandleFunc("GET /stream/{ticket}", func(w http.ResponseWriter, r *http.Request) { n.relay.Attach(w, r, r.PathValue("ticket")) })
		n.web = httptest.NewServer(mux)
		t.Cleanup(n.web.Close)
		made = append(made, n)
	}
	made[0].other, made[1].other = made[1], made[0]
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go made[0].RunLoop(ctx, 200*time.Millisecond)
	return made[0], made[1]
}

func (n *node) state(t *testing.T) Folder {
	t.Helper()
	all, _, err := n.all(context.Background())
	if err != nil || len(all) != 1 {
		t.Fatal(all, err)
	}
	return all[0]
}

// program faz de programa do computador: atende cada chamada com um eco.
func (n *node) program(ctx context.Context) {
	tag, served := "", map[string]bool{}
	for ctx.Err() == nil {
		view, err := n.WaitAgent(ctx, tag)
		if err != nil {
			return
		}
		tag = view.Tag
		for _, call := range view.Calls {
			if !served[call.Ticket] {
				served[call.Ticket] = true
				if conn, err := upgrade(n.web.URL + "/stream/" + call.Ticket); err == nil {
					go func() { _, _ = io.Copy(conn, conn); conn.Close() }()
				}
			}
		}
	}
}

func active(t *testing.T) (a, b *node) {
	ctx := context.Background()
	a, b = nodes(t)
	if _, err := a.Offer(ctx, Folder{ID: shareID, PairingID: pairID, Name: "Fotos", Write: true, Minutes: 60}); err != nil {
		t.Fatal(err)
	}
	if got := b.state(t); got.State != StatePendingIn || got.Direction != In || !got.Write || got.Name != "Fotos" {
		t.Fatalf("%+v", got)
	}
	if _, err := b.Accept(ctx, shareID, true); err != nil {
		t.Fatal(err)
	}
	if f, g := a.state(t), b.state(t); f.State != StateActive || g.State != StateActive || !g.Linked || f.ExpiresAt == nil {
		t.Fatalf("%+v %+v", f, g)
	}
	return a, b
}

func open(t *testing.T, b *node) (io.ReadWriteCloser, string) {
	t.Helper()
	ticket, err := b.Connect(context.Background(), shareID)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := upgrade(b.web.URL + "/stream/" + ticket)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.WriteString(conn, "ola")
	got := make([]byte, 3)
	if _, err := io.ReadFull(conn, got); err != nil || string(got) != "ola" {
		t.Fatal(string(got), err)
	}
	return conn, ticket
}

// closes mede quanto tempo a ligacao ainda dura.
func closes(t *testing.T, conn io.Reader) time.Duration {
	t.Helper()
	started, done := time.Now(), make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, conn); close(done) }()
	select {
	case <-done:
	case <-time.After(4 * time.Second):
		t.Fatal("a ligação continuou aberta")
	}
	return time.Since(started)
}

func TestStreamsLiveWithTheShare(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a, b := active(t)
	if _, err := b.Connect(ctx, shareID); statusOf(err) != http.StatusServiceUnavailable {
		t.Fatalf("sem programa aberto: %v", err)
	}
	go a.program(ctx)
	time.Sleep(100 * time.Millisecond)
	conn, ticket := open(t, b)
	if _, err := upgrade(b.web.URL + "/stream/" + ticket); statusOf(err) != http.StatusForbidden {
		t.Fatalf("o bilhete serviu duas vezes: %v", err)
	}
	if _, err := a.End(ctx, shareID); err != nil {
		t.Fatal(err)
	}
	if took := closes(t, conn); took > 200*time.Millisecond {
		t.Fatalf("revogar demorou %v a cortar", took)
	}
	time.Sleep(200 * time.Millisecond)
	if got := b.state(t); got.State != StateEnded || got.Linked {
		t.Fatalf("o outro lado não soube: %+v", got)
	}
	if _, err := b.Connect(ctx, shareID); err == nil {
		t.Fatal("ligou depois de revogada")
	}
	if _, err := upgrade(a.web.URL + "/peer/" + pairID + "/folder/" + shareID); statusOf(err) != http.StatusGone {
		t.Fatal(err)
	}
}

func TestCutWhenItExpiresOrTheMediumCloses(t *testing.T) {
	for _, close := range []func(a *node){
		func(a *node) { a.blocked = true },
		func(a *node) { _, _ = a.db.Exec(`UPDATE mesh_folders SET expires_at = CURRENT_TIMESTAMP`) },
	} {
		ctx, cancel := context.WithCancel(context.Background())
		a, b := active(t)
		go a.program(ctx)
		time.Sleep(100 * time.Millisecond)
		conn, _ := open(t, b)
		close(a)
		closes(t, conn)
		cancel()
	}
}

func TestAgreementEdges(t *testing.T) {
	ctx := context.Background()
	a, b := active(t)
	other := b.pairing()
	other.ID = "99999999-2222-4333-8444-555555555555"
	for _, m := range []message{{Action: "end", ShareID: shareID}, {Action: "offer", ShareID: shareID, Name: "x"}} {
		if err := a.receive(ctx, other, m); err == nil {
			t.Fatalf("outro nó mexeu na partilha: %+v", m)
		}
	}
	for _, m := range []message{{Action: "offer", ShareID: "../x", Name: "a"}, {Action: "offer", ShareID: strings.Repeat("a", 32), Name: "a\nb"},
		{Action: "offer", ShareID: strings.Repeat("a", 32), Name: strings.Repeat("é", 81)}, {Action: "offer", ShareID: strings.Repeat("a", 32), Name: "a", Minutes: -1},
		{Action: "accept", ShareID: shareID}, {Action: "x", ShareID: shareID}} {
		if err := b.receive(ctx, b.pairing(), m); err == nil {
			t.Fatalf("aceitou %+v", m)
		}
	}
	// O outro desligado: acaba ja deste lado e o aviso segue quando ele voltar.
	a.offline = true
	if _, err := a.End(ctx, shareID); err != nil || a.state(t).State != StateEnded || b.state(t).State != StateActive {
		t.Fatal(err)
	}
	a.offline = false
	for range 30 {
		if time.Sleep(100 * time.Millisecond); b.state(t).State == StateEnded {
			return
		}
	}
	t.Fatal("o aviso não foi repetido")
}
