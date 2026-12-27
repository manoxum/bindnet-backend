package live_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
)

// browser faz de pagina do painel de A.
type browser struct {
	t       *testing.T
	node    *bindnet
	cookies []*http.Cookie
}

func (b *bindnet) login(t *testing.T) *browser {
	t.Helper()
	page := &browser{t: t, node: b}
	response, _ := page.post("/api/auth/login", map[string]string{"username": "dono", "password": panelPassword}, nil)
	if page.cookies = response.Cookies(); response.StatusCode != http.StatusNoContent || len(page.cookies) == 0 {
		t.Fatalf("login: %d", response.StatusCode)
	}
	return page
}

func (p *browser) headers() http.Header {
	header := http.Header{"Origin": {p.node.panel.URL}, "Sec-Fetch-Site": {"same-origin"}}
	for _, cookie := range p.cookies {
		header.Add("Cookie", cookie.Name+"="+cookie.Value)
	}
	return header
}

func (p *browser) post(path string, body any, change func(http.Header)) (*http.Response, string) {
	p.t.Helper()
	data, _ := json.Marshal(body)
	request, _ := http.NewRequest(http.MethodPost, p.node.panel.URL+path, bytes.NewReader(data))
	request.Header = p.headers()
	if change != nil {
		change(request.Header)
	}
	response, err := p.node.panel.Client().Do(request)
	if err != nil {
		p.t.Fatal(err)
	}
	defer response.Body.Close()
	text, _ := io.ReadAll(response.Body)
	return response, strings.TrimSpace(string(text))
}

func (p *browser) ticket(id string) string {
	p.t.Helper()
	response, text := p.post("/api/mesh/terminal/tickets", map[string]string{"pairingId": id, "password": panelPassword}, nil)
	var out struct{ Ticket string }
	if response.StatusCode != http.StatusOK || json.Unmarshal([]byte(text), &out) != nil || out.Ticket == "" {
		p.t.Fatalf("bilhete: %d %s", response.StatusCode, text)
	}
	return out.Ticket
}

func (p *browser) open(id string, change func(*flow.Request)) *screen {
	p.t.Helper()
	conn, response, err := websocket.Dial(context.Background(), p.node.panel.URL+"/api/mesh/terminal/ws", &websocket.DialOptions{HTTPClient: p.node.panel.Client(), HTTPHeader: p.headers()})
	if err != nil {
		p.t.Fatalf("websocket: %v (%v)", err, response)
	}
	conn.SetReadLimit(1 << 20)
	s := &screen{t: p.t, conn: conn}
	p.t.Cleanup(func() { conn.CloseNow() })
	request := flow.Request{Type: flow.TypeOpen, Username: "bn-a", Password: sshPassword, Columns: 80, Rows: 24}
	if change != nil {
		change(&request)
	}
	if request.Ticket == "" {
		request.Ticket = p.ticket(id)
	}
	s.control(request)
	go s.listen()
	return s
}
