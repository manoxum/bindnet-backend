package remotecontrol

import (
	"testing"

	"bindnet/backend/internal/trace"
)

func captured(fn func()) trace.Event {
	var got trace.Event
	trace.SetSink(func(e trace.Event) { got = e })
	defer trace.SetSink(func(trace.Event) {})
	fn()
	return got
}

// O canal nunca pode ter hífen: internal/trace recusa-o (clean.go, "channel invalido").
func TestReportAgreementChannelHasNoHyphen(t *testing.T) {
	got := captured(func() {
		reportAgreement(Control, "n", Grant{State: StateNone}, Grant{State: StateActive, Terms: Terms{Mode: ModeReceive}})
	})
	if got.Channel != "control" || got.Action != "agreement_changed" || got.Direction != trace.In {
		t.Errorf("%+v", got)
	}
	got = captured(func() { reportAgreement(Display, "n", Grant{State: StateActive}, Grant{State: StateEnded}) })
	if got.Channel != "display" || got.Details["from"] != StateActive || got.Details["to"] != StateEnded {
		t.Errorf("%+v", got)
	}
}

// "byPin" seria descartado pelo rasto por acabar em "pin" (clean.go); por isso "method".
func TestReportAccessNeverUsesAKeyThatSoundsSecret(t *testing.T) {
	got := captured(func() { reportAccess(Control, "n", false, true, "senha ou PIN errado") })
	if got.Action != "pin_failed" || got.Result != "failed" || got.Details["method"] != "code" {
		t.Errorf("%+v", got)
	}
	got = captured(func() { reportAccess(Control, "n", true, false, "") })
	if got.Action != "pin_verified" || got.Result != "ok" || got.Details["method"] != "password" {
		t.Errorf("%+v", got)
	}
}
