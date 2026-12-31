package backup

import (
	"net/http"
	"testing"

	"bindnet/backend/internal/trace"
)

func TestRegisterRoutesHasNoConflicts(t *testing.T) {
	RegisterRoutes(http.NewServeMux(), nil, NewService(nil, nil, nil), nil)
}

// A retenção automática só deve aparecer no rasto quando apaga alguma cópia.
func TestReportPruneOnlyWhenSomethingWasRemoved(t *testing.T) {
	var got *trace.Event
	trace.SetSink(func(e trace.Event) { got = &e })
	defer trace.SetSink(func(trace.Event) {})

	reportPrune("local", 0)
	if got != nil {
		t.Fatalf("sem remocao nao devia registar nada, got %+v", got)
	}

	reportPrune("local", 3)
	if got == nil || got.Channel != "backup" || got.Action != "backup_pruned" || got.Items != 3 || got.Object != "local" {
		t.Errorf("%+v", got)
	}
}
