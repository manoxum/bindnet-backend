package tracecapture

import (
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/trace"
)

func TestPickedZipIsADownload(t *testing.T) {
	e, _, keep := classify("POST /api/files/pub/r/{token}", httptest.NewRequest("POST", "/x", nil), 200)
	if !keep || e.Action != "downloaded" || e.Direction != trace.Out {
		t.Error("o .zip dos escolhidos e uma descarga", e.Action)
	}
	if _, _, keep := classify("POST /api/files/r/{token}", httptest.NewRequest("POST", "/x?unlock=1", nil), 204); keep {
		t.Error("acertar na senha nao leva nada")
	}
	if e, _, keep := classify("POST /api/files/r/{token}", httptest.NewRequest("POST", "/x?unlock=1", nil), 403); !keep || e.Action != "refused" {
		t.Error("errar a senha fica registado", e.Action)
	}
	if e, _, _ := classify("POST /api/files/box/{id}", httptest.NewRequest("POST", "/x", nil), 200); e.Action == "downloaded" {
		t.Error("enviar para uma caixa nao e descarregar")
	}
}
