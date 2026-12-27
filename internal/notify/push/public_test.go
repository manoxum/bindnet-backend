package push

import (
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/notify"
)

func TestDescribeHidesNames(t *testing.T) {
	for _, tc := range []struct{ kind, title, want string }{
		{"files", "📤 «segredo.pdf» descarregado", "Ficheiro descarregado"},
		{"files", "📤 Pasta «segredo» descarregada", "Pasta descarregada"},
		{"files", "📨 Ficheiro de segredo", "Ficheiro à espera da sua aceitação"},
		{"files", "📥 Ficheiro recebido", "Ficheiro recebido"},
		{"pairing", "📡 segredo sem resposta", "Um Bindnet deixou de responder"},
		{"pairing", "🔐 SSH para segredo não abriu", "Novidade num emparelhamento"},
		{"system", "🔴 segredo em baixo", "Um serviço vigiado está em baixo"},
		{"system", "📊 Consumo alto: segredo", "Consumo alto de um dispositivo"},
		{"system", "⚠️ Cópia de segurança com falhas", "Cópia de segurança com falhas"},
		{"outra", "segredo", "Novo alerta do Bindnet"},
	} {
		msg, _ := describe(notify.Item{ID: 7, Kind: tc.kind, Title: tc.title, Message: "segredo", Link: "/files?token=segredo#receive"})
		if msg.Title != tc.want || strings.Contains(string(msg.encode()), "segredo") {
			t.Errorf("%q: %s", tc.title, msg.encode())
		}
	}
	if _, ttl := describe(notify.Item{Kind: "pairing", Title: "🔐 Pedido de acesso SSH"}); ttl != time.Minute {
		t.Error("um pedido que expira nao pode chegar depois")
	}
}

func TestPanelPath(t *testing.T) {
	for link, want := range map[string]string{
		"/bindnets": "/bindnets", "/files#receive": "/files#receive", "": "/", "https://mau.example/x": "/", "//mau.example": "/",
		"/\\mau.example": "/", "javascript:alert(1)": "/", "/a?code=1": "/a",
	} {
		if got := panelPath(link); got != want {
			t.Errorf("%q: %q", link, got)
		}
	}
}

func TestBrowserLabel(t *testing.T) {
	for agent, want := range map[string]string{
		"Mozilla/5.0 (Linux; Android 15) AppleWebKit Chrome/140 Mobile Safari/537.36":    "Chrome em Android",
		"Mozilla/5.0 (Windows NT 10.0) AppleWebKit Chrome/140 Safari/537.36 Edg/140":     "Edge em Windows",
		"Mozilla/5.0 (iPhone; CPU iPhone OS 18 like Mac OS X) AppleWebKit Safari/604":    "Safari em iPhone",
		"Mozilla/5.0 (X11; Ubuntu; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0": "Firefox em Linux",
		"": "Navegador",
	} {
		if got := browserLabel(agent); got != want {
			t.Errorf("%q", got)
		}
	}
}
