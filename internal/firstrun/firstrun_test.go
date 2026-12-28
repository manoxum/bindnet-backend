package firstrun

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const good = "username=ana&password=senha-comprida&confirm=senha-comprida&domain=Casa.lan"

func newAssistant(created *[]string) *assistant {
	return &assistant{port: "8532", caPEM: "ca", completed: func() {}, create: func(_ *http.Request, user, _, base string) error {
		*created = append(*created, user+"@"+base)
		return nil
	}}
}

func send(a *assistant, method, remote, host, origin, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "/", strings.NewReader(body))
	r.RemoteAddr, r.Host = remote, host
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Header.Set("X-Forwarded-For", "127.0.0.1") // nunca conta
	if origin != "" {
		r.Header.Set("Origin", origin)
	}
	w := httptest.NewRecorder()
	a.local().ServeHTTP(w, r)
	return w
}

func TestOnlyThisComputer(t *testing.T) {
	var created []string
	a := newAssistant(&created)
	for name, c := range map[string][3]string{
		"rede local":      {"192.168.1.20:5", "127.0.0.1:8532", "http://localhost"},
		"ponto de acesso": {"192.168.12.5:5", "localhost:8532", "http://localhost"},
		"contentor":       {"10.91.0.30:5", "localhost:8532", "http://localhost"},
		"rebinding":       {"127.0.0.1:5", "evil.example:8532", "http://evil.example:8532"},
		"outra pagina":    {"127.0.0.1:5", "127.0.0.1:8532", "http://evil.example"},
		"outro servidor":  {"127.0.0.1:5", "127.0.0.1:8532", "http://localhost:3000"},
		"origem nula":     {"127.0.0.1:5", "127.0.0.1:8532", "null"},
		"sem origem":      {"127.0.0.1:5", "127.0.0.1:8532", ""},
	} {
		if w := send(a, "POST", c[0], c[1], c[2], good); w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if len(created) != 0 {
		t.Fatal("nada devia ter sido criado", created)
	}
}

func TestConcludesOnce(t *testing.T) {
	for _, c := range [][3]string{
		{"10.91.0.1:5", "127.0.0.1:8532", "http://localhost"},      // Docker: porta 80 para a de loopback
		{"127.0.0.1:5", "localhost:9000", "http://localhost:9000"}, // tunel SSH
	} {
		var created []string
		a := newAssistant(&created)
		if w := send(a, "POST", c[0], c[1], c[2], good); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "https://admin.bindnet.casa.lan/") {
			t.Fatal(w.Code, w.Body.String())
		}
		if w := send(a, "POST", c[0], c[1], c[2], good); w.Code != http.StatusConflict {
			t.Fatal("segunda vez:", w.Code)
		}
		if len(created) != 1 || created[0] != "ana@casa.lan" {
			t.Fatal(created)
		}
	}
}

func TestRefusesBadInput(t *testing.T) {
	var created []string
	a := newAssistant(&created)
	for _, change := range []url.Values{
		{"username": {""}}, {"password": {"curta"}, "confirm": {"curta"}}, {"confirm": {"outra-senha-longa"}},
		{"domain": {""}}, {"domain": {"a b;c"}},
	} {
		form, _ := url.ParseQuery(good)
		for key, value := range change {
			form[key] = value
		}
		if w := send(a, "POST", "127.0.0.1:5", "localhost:8532", "http://localhost", form.Encode()); w.Code != http.StatusUnprocessableEntity {
			t.Errorf("%v: %d", change, w.Code)
		}
	}
	a.blocked = "bloqueado"
	if w := send(a, "POST", "127.0.0.1:5", "localhost:8532", "http://localhost", good); w.Code != http.StatusConflict || len(created) != 0 {
		t.Fatal(w.Code, created)
	}
}

func TestPublicPageOnlyOnLocalhost(t *testing.T) {
	var created []string
	for host, want := range map[string]int{"localhost": 200, "127.0.0.1": 200, "192.168.1.5": 404} {
		r := httptest.NewRequest("GET", "/bindnet-setup", nil)
		r.Host = host
		w := httptest.NewRecorder()
		newAssistant(&created).public(w, r)
		if w.Code != want || want == 200 && !strings.Contains(w.Body.String(), `action="http://127.0.0.1:8532/"`) {
			t.Error(host, w.Code)
		}
	}
}
