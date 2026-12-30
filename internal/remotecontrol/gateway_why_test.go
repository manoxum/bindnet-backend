package remotecontrol

import (
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing"
)

func TestSaysWhyANearAgreementIsNotSought(t *testing.T) {
	now := time.Now()
	active := entry{pairing.Pairing{ID: "a", State: pairing.StateActive}, Grant{State: StateActive, Near: true}}
	if why := closedToInternet(active, now); !strings.Contains(why, "PIN") {
		t.Fatalf("perto: %q", why)
	}
	active.grant.Near = false
	if why := closedToInternet(active, now); !strings.Contains(why, "Meios") {
		t.Fatalf("meios: %q", why)
	}
	active.grant.State = StateEnded
	if why := closedToInternet(active, now); why != "" {
		t.Fatalf("sem acordo nao se diz nada: %q", why)
	}
}
