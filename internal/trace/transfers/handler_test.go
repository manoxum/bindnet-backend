package transfers

import (
	"testing"

	"bindnet/backend/internal/trace"
)

func TestTheCallerChoosesNeitherChannelNorSource(t *testing.T) {
	e := transfer{Sent: true, Object: "nota.txt", Result: "ok"}.event()
	if e.Channel != "files" || e.Action != "sent" || e.Direction != trace.Out || e.Source != "desktop" {
		t.Fatalf("%+v", e)
	}
	if got := (transfer{}).event(); got.Direction != trace.In || got.Action != "received" {
		t.Fatalf("%+v", got)
	}
}
