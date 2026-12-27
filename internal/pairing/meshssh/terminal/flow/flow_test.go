package flow

import (
	"bytes"
	"context"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseRefusesBrokenMessagesWithoutQuotingThem(t *testing.T) {
	broken := []string{"", "null", "[]", "{", `{"type":"segredo"}`, `{"type":"open","password":"segredo"}`, `{"type":"open","password":segredo}`,
		`{"type":"resize","cols":0,"rows":24}`, `{"type":"resize","cols":80,"rows":99999}`, `{"type":"resize","cols":-1,"rows":-1}`,
		`{"type":"ack"}`, `{"type":"ack","bytes":-5}`, `{"type":"ack","bytes":1e99}`, "\xff\xfe", strings.Repeat("[", 20000)}
	for _, text := range broken {
		_, err := Parse([]byte(text))
		if err == nil {
			t.Errorf("aceitou %.40q", text)
		} else if strings.Contains(err.Error(), "segredo") {
			t.Errorf("o erro cita o conteudo: %v", err)
		}
	}
	if r, err := Parse([]byte(`{"type":"open","cols":80,"rows":24,"username":"ana"}`)); err != nil || r.Username != "ana" {
		t.Error(r, err)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(`{"type":"ack","bytes":1}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		if r, err := Parse(data); err == nil && (r.Columns < 0 || r.Columns > maxColumns || r.Bytes < 0) && r.Type != TypeKeep && r.Type != TypeAck {
			t.Errorf("passou %+v", r)
		}
	})
}

func TestOutputStopsWhenTheBrowserDoesNotDraw(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	var sent atomic.Int64
	out := NewOutput(ctx, func(p []byte) error { sent.Add(int64(len(p))); return nil })
	finished := make(chan error, 1)
	go func() { _, err := out.Write(make([]byte, 3*OutputWindow)); finished <- err }()
	time.Sleep(50 * time.Millisecond)
	if sent.Load() != OutputWindow {
		t.Fatalf("enviou %d sem confirmacao (janela %d)", sent.Load(), OutputWindow)
	}
	if out.Ack(OutputWindow+1) == nil || out.Ack(0) == nil || out.Ack(-1) == nil {
		t.Error("aceitou confirmacoes impossiveis")
	}
	if err := out.Ack(OutputWindow); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	if sent.Load() != 2*OutputWindow {
		t.Fatalf("depois de confirmar enviou %d", sent.Load())
	}
	cancel()
	if err := <-finished; err == nil {
		t.Error("fechar devia libertar quem espera")
	}
}

func TestInputKeepsOrderAndIsBounded(t *testing.T) {
	in, ctx := NewInput(), context.Background()
	if in.Put(make([]byte, InputWindow)) != nil || in.Put([]byte("x")) == nil {
		t.Error("o limite de entrada nao se aplica")
	}
	in = NewInput()
	reader, writer := io.Pipe()
	var taken atomic.Int64
	go in.Run(ctx, writer, func(n int) { taken.Add(int64(n)) })
	want := []byte(strings.Repeat("olá mundo ", 10000))
	for part := want; len(part) > 0; part = part[min(len(part), 777):] {
		if err := in.Put(part[:min(len(part), 777)]); err != nil {
			t.Fatal(err)
		}
	}
	got := make([]byte, len(want))
	if _, err := io.ReadFull(reader, got); err != nil || !bytes.Equal(got, want) {
		t.Error("a entrada chegou trocada")
	}
	if missing := len(want) - int(taken.Load()); missing >= 2*takenStep {
		t.Errorf("faltou avisar de %d bytes", missing)
	}
}
