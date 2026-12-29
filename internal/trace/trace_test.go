package trace

import (
	"net/url"
	"strings"
	"testing"
	"time"
)

func sample() Event {
	return Event{Source: "backend", Channel: "send", Action: "file", Direction: Out, Result: "ok", Object: "relatorio.pdf"}
}

func TestCleanKeepsMetadataOnly(t *testing.T) {
	e := sample()
	// Enderecos de documentacao: nunca os de uma maquina real.
	e.IP, e.MAC, e.Object = "192.0.2.10", "00-00-5E-00-53-01", "a\nb"+strings.Repeat("é", 400)
	e.Details = map[string]any{"password": "x", "clipboardText": "y", "pin": "1", "port": 22, "nested": map[string]any{"a": 1}}
	got, err := clean(e, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.IP != "192.0.2.10" || got.MAC != "00:00:5e:00:53:01" || len([]rune(got.Object)) != maxText || strings.Contains(got.Object, "\n") {
		t.Fatalf("%+v", got)
	}
	if len(got.Details) != 1 || got.Details["port"] != 22 || !uuid.MatchString(got.ID) {
		t.Fatalf("%+v", got.Details)
	}
	e.Channel = "clipboard"
	if got, _ = clean(e, time.Now()); got.Object != "" {
		t.Fatal("texto copiado no rasto")
	}
	e.IP, e.MAC = "nao e", "nao e"
	if got, _ = clean(e, time.Now()); got.IP != "" || got.MAC != "" {
		t.Fatalf("%+v", got)
	}
	e.Direction = "up"
	if _, err := clean(e, time.Now()); err == nil {
		t.Fatal("sentido invalido aceite")
	}
}

func TestHashSurvivesTheDatabase(t *testing.T) {
	e := sample()
	e.At, e.Details = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), map[string]any{"port": 22}
	read := e
	read.Seq, read.At, read.Details = 9, e.At.In(time.FixedZone("x", 3600)), map[string]any{"port": float64(22)}
	if sum(e) != sum(read) {
		t.Fatal("o hash mudou depois de ler")
	}
	read.Object = "outro.pdf"
	if sum(e) == sum(read) {
		t.Fatal("alteracao nao detetada")
	}
}

func TestBadFiltersAreRefused(t *testing.T) {
	for _, query := range []string{"direction=up", "pairing=1", "channel=A%27", "from=ontem", "before=0", "limit=201"} {
		values, _ := url.ParseQuery(query)
		if _, err := parse(values); err == nil {
			t.Fatalf("aceite: %s", query)
		}
	}
	values, _ := url.ParseQuery("direction=in&channel=send&limit=20&before=7")
	f, err := parse(values)
	condition, args := f.where()
	if err != nil || f.Limit != 20 || len(args) != 3 || strings.Contains(condition, "send") {
		t.Fatalf("%v %s %v", err, condition, args)
	}
}
