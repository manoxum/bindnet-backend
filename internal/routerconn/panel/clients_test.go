package panel

import (
	"net/http/httptest"
	"testing"

	"bindnet/backend/internal/routerconn"
	"bindnet/backend/internal/routerconn/huawei"
)

func TestWriteRouterErrorStatusCodes(t *testing.T) {
	cases := []struct {
		err  error
		code int
	}{
		{huawei.ErrNotConfigured, 409},
		{huawei.ErrCommandFailed, 502},
		{routerconn.ErrBusy, 409},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		writeRouterError(rec, c.err)
		if rec.Code != c.code {
			t.Fatalf("%v: esperava %d, veio %d", c.err, c.code, rec.Code)
		}
	}
}
