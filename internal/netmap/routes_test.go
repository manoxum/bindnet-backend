package netmap

import (
	"net/http"
	"testing"

	"bindnet/backend/internal/files"
	"bindnet/backend/internal/pairing"
)

func TestRoutesLiveBesideTheOthers(t *testing.T) {
	mux := http.NewServeMux()
	pairing.RegisterRoutes(mux, nil, &pairing.Service{}, nil)
	files.NewPeers(&files.Service{}, nil).RegisterPeerRoutes(mux)
	RegisterRoutes(mux, nil, nil, nil, nil, nil)
}
