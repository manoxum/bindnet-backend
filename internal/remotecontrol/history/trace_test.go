package history

import (
	"testing"
	"time"

	"bindnet/backend/internal/trace"
)

// Início e fim de uma sessão (quem viu ou controlou o quê) têm de chegar ao
// rasto auditável - nunca o que se fez durante ela.
func TestSessionStartAndEndGoToTrace(t *testing.T) {
	var events []trace.Event
	trace.SetSink(func(e trace.Event) { events = append(events, e) })
	defer trace.SetSink(func(trace.Event) {})

	l := New(nil)
	l.Observe(status(seeing), start)
	if len(events) != 1 || events[0].Action != "session_started" || events[0].Channel != "control" || events[0].PairingID != pairID {
		t.Fatalf("%+v", events)
	}
	l.End(pairID, "control", start.Add(10*time.Second))
	if len(events) != 2 || events[1].Action != "session_ended" || events[1].Details["seconds"] != int64(10) {
		t.Fatalf("%+v", events)
	}
}
