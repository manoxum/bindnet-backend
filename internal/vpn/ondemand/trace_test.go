package ondemand

import (
	"context"
	"testing"
	"time"

	"bindnet/backend/internal/trace"
)

func captured(fn func()) []trace.Event {
	var got []trace.Event
	trace.SetSink(func(e trace.Event) { got = append(got, e) })
	defer trace.SetSink(func(trace.Event) {})
	fn()
	return got
}

// O canal nunca pode ter hifen (internal/trace/clean.go so aceita [a-z][a-z0-9_]*).
func TestVPNServiceChannelHasNoHyphen(t *testing.T) {
	got := captured(func() { reportStart("vpn-egress", true) })
	if len(got) != 1 || got[0].Channel != "vpn" || got[0].Action != "service_started" || got[0].Result != "ok" || got[0].Object != "vpn-egress" {
		t.Errorf("%+v", got)
	}
}

func TestVPNServiceReportsFailureAndStop(t *testing.T) {
	got := captured(func() { reportStart("vpn-snx", false) })
	if len(got) != 1 || got[0].Action != "service_start_failed" || got[0].Result != "failed" {
		t.Errorf("%+v", got)
	}
	got = captured(func() { reportStop("vpn-snx") })
	if len(got) != 1 || got[0].Action != "service_stopped" || got[0].Result != "ok" || got[0].Reason != "idle" {
		t.Errorf("%+v", got)
	}
}

// Ensure so regista quando arranca de verdade; Reap so quando para de verdade.
func TestEnsureAndReapReportRealTransitionsOnly(t *testing.T) {
	worker, now, busy := &fakeWorker{}, time.Unix(0, 0), false
	service := &Service{Name: "vpn-egress", Worker: worker, Idle: time.Minute, now: func() time.Time { return now },
		Healthy: func(context.Context) bool { return true }, Busy: func(context.Context) bool { return busy }}
	ctx := context.Background()

	got := captured(func() {
		service.Ensure(ctx)
		service.Ensure(ctx) // ja ligado: nao repete o registo
	})
	if len(got) != 1 || got[0].Action != "service_started" {
		t.Fatalf("%+v", got)
	}

	now = now.Add(2 * time.Minute)
	got = captured(func() { service.Reap(ctx) })
	if len(got) != 1 || got[0].Action != "service_stopped" {
		t.Fatalf("%+v", got)
	}
}
