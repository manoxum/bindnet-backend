package edge

import (
	"crypto/tls"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

// socket abre um WebSocket pelo nginx de A.
func (r *rig) socket(t *testing.T, name string) *tls.Conn {
	t.Helper()
	conn, err := tls.Dial("tcp", ipA+":443", &tls.Config{RootCAs: r.roots, ServerName: name})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(time.Minute))
	io.WriteString(conn, "GET /ws HTTP/1.1\r\nHost: "+name+"\r\nUpgrade: websocket\r\nConnection: Upgrade\r\n\r\n")
	buffer := make([]byte, 4096)
	size, err := conn.Read(buffer)
	if err != nil || !strings.HasPrefix(string(buffer[:size]), "HTTP/1.1 101") {
		t.Fatalf("%v %q", err, buffer[:size])
	}
	return conn
}

// pings mede idas e voltas de 4 bytes, por ordem crescente.
func pings(t *testing.T, conn *tls.Conn, count int) []time.Duration {
	t.Helper()
	times, buffer := make([]time.Duration, 0, count), make([]byte, 4)
	for range count {
		sent := time.Now()
		io.WriteString(conn, "ping")
		if _, err := io.ReadFull(conn, buffer); err != nil || string(buffer) != "ping" {
			t.Fatal(err)
		}
		times = append(times, time.Since(sent))
	}
	slices.Sort(times)
	return times
}

// TestEdgeLatency compara o mesmo servico de C pedido diretamente e por B.
func TestEdgeLatency(t *testing.T) {
	r := start(t)
	measure := func(name string) []time.Duration {
		var times []time.Duration
		for range 2000 {
			sent := time.Now()
			if response, _ := r.get(t, r.client, "GET", "https://"+name+"/", nil); response.StatusCode != 200 {
				t.Fatal(response.Status)
			}
			times = append(times, time.Since(sent))
		}
		slices.Sort(times)
		return times
	}
	// Numa ligacao ja aberta so conta o salto: sem apertos de mao pelo meio.
	open := map[string]*tls.Conn{direct: r.socket(t, direct), service: r.socket(t, service)}
	for round := range 3 {
		for _, name := range []string{direct, service} {
			times := pings(t, open[name], 5000)
			t.Logf("ronda %d WebSocket %s: mediana %s p95 %s p99 %s", round+1, name, times[2500], times[4750], times[4950])
		}
	}
	for round := range 3 {
		for _, name := range []string{direct, service} {
			times := measure(name)
			t.Logf("ronda %d %s: mediana %s p95 %s p99 %s", round+1, name, times[1000], times[1900], times[1980])
		}
	}
	for _, name := range []string{direct, service, direct, service} {
		sent := time.Now()
		_, body := r.get(t, r.client, "GET", "https://"+name+"/big", nil)
		t.Logf("100 MB %s: %.0f MB/s", name, float64(len(body))/1e6/time.Since(sent).Seconds())
	}
}
