package httplog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func logLine(at time.Time, status int) string {
	return fmt.Sprintf(`{"t":"%s","c":"10.0.0.2","h":"loja.teste","m":"GET","u":"/","s":"%d"}`+"\n", at.Format(time.RFC3339), status)
}

func writeLog(t *testing.T, content string) *Service {
	t.Helper()
	svc := NewService(t.TempDir(), fakeReload{})
	if err := os.MkdirAll(filepath.Dir(svc.logPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(svc.logPath(), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return svc
}

func TestSeriesCountsByMinuteAndClass(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 30, 40, 0, time.UTC)
	svc := writeLog(t, logLine(now.Add(-2*time.Hour), 200)+
		logLine(now.Add(-time.Minute), 200)+logLine(now.Add(-time.Minute), 304)+"lixo\n"+
		logLine(now, 404)+logLine(now, 502)+`{"t":"incompleta`)
	points, complete, err := svc.Series(now)
	if err != nil || !complete || len(points) != seriesMinutes {
		t.Fatalf("%d pontos, completo %v: %v", len(points), complete, err)
	}
	if p := points[seriesMinutes-2]; p.Requests != 2 || p.Success != 1 || p.Redirects != 1 {
		t.Errorf("minuto anterior = %+v", p)
	}
	if p := points[seriesMinutes-1]; p.Requests != 2 || p.ClientErrors != 1 || p.ServerErrors != 1 {
		t.Errorf("minuto atual = %+v", p)
	}
	if points[0].Requests != 0 {
		t.Error("um pedido anterior a janela nao pode contar")
	}
}

func TestSeriesSaysWhenLogTailIsTooShort(t *testing.T) {
	now := time.Date(2026, 12, 27, 10, 30, 40, 0, time.UTC)
	line := logLine(now, 200)
	svc := writeLog(t, strings.Repeat(line, 2*maxScanBytes/len(line)))
	if _, complete, err := svc.Series(now); err != nil || complete {
		t.Fatalf("completo = %v, %v", complete, err)
	}
}

func TestSeriesWithoutLog(t *testing.T) {
	points, complete, err := NewService(t.TempDir(), fakeReload{}).Series(time.Now())
	if err != nil || !complete || len(points) != seriesMinutes {
		t.Fatalf("%d pontos, completo %v: %v", len(points), complete, err)
	}
}
