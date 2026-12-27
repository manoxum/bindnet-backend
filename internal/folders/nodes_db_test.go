package folders

import (
	"bufio"
	"cmp"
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
	"bindnet/backend/internal/pairing/protocol"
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
	mobile  bool // o outro lado e um celular
	medium  string
}

func (n *node) pairing() pairing.Pairing {
	return pairing.Pairing{ID: pairID, State: pairing.StateActive, PeerName: "outro", SharedKey: strings.Repeat("ab", 32), Role: pairing.RoleIssuer, Mobile: n.mobile}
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
	var m Message
	_ = json.Unmarshal(raw, &m)
	return n.other.Receive(ctx, p, m)
}

// DialAny liga-se como a serio, para o caminho pedido ser o que o outro no serve.
func (n *node) DialAny(ctx context.Context, p pairing.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	address := n.other.web.Listener.Addr().String()
	_, port, _ := net.SplitHostPort(address)
	stream, err := protocol.Upgrade(ctx, address, port, p, suffix, name, patience)
	if status := protocol.PeerStatus(err); status != 0 {
		return nil, refusal{status, err.Error()}
	}
	return stream, err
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
		mux.HandleFunc("GET /_bindnet/pairing/{id}/folder/{share}", func(w http.ResponseWriter, r *http.Request) {
			n.Serve(w, r, &relay.Stream{Folder: r.PathValue("share"), Pairing: r.PathValue("id"), Medium: cmp.Or(n.medium, "network"), Incoming: true})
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
