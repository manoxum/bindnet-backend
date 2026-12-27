package ondemand

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

type fakeWorker struct {
	running bool
	calls   []string
}

func (f *fakeWorker) Call(_ context.Context, _, path string, _, dest any) error {
	action := path[strings.LastIndex(path, "/")+1:]
	switch action {
	case "status":
		data, _ := json.Marshal(map[string]bool{"running": f.running})
		return json.Unmarshal(data, dest)
	case "start":
		f.running = true
	case "stop":
		f.running = false
	}
	f.calls = append(f.calls, action)
	return nil
}

func TestStartsOnUseAndStopsOnlyWhenIdle(t *testing.T) {
	worker, now, busy := &fakeWorker{}, time.Unix(0, 0), false
	service := &Service{Name: "vpn-egress", Worker: worker, Idle: time.Minute, now: func() time.Time { return now },
		Healthy: func(context.Context) bool { return true }, Busy: func(context.Context) bool { return busy }}
	ctx := context.Background()
	service.Ensure(ctx)
	service.Ensure(ctx)
	release := service.Hold()
	now = now.Add(2 * time.Minute)
	service.Reap(ctx)
	release()
	release()
	service.Reap(ctx)
	now, busy = now.Add(2*time.Minute), true
	service.Reap(ctx)
	if !worker.running {
		t.Fatal("parou com canal aberto, uso recente ou ligacao de pe")
	}
	now, busy = now.Add(2*time.Minute), false
	service.Reap(ctx)
	if got := strings.Join(worker.calls, ","); got != "start,stop" {
		t.Fatalf("chamadas: %s", got)
	}
	if service.Running(ctx) {
		t.Fatal("Running nao pode arrancar nem dizer que esta ligado")
	}
}
