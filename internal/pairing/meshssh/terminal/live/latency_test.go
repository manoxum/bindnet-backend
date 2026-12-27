package live_test

import (
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func sum(text string) [32]byte { return sha256.Sum256([]byte(text)) }

// TestEchoLatency compara o eco de uma tecla: direto ao sshd, por "ssh" na porta
// local da malha (o que ja havia) e pelo terminal do painel.
func TestEchoLatency(t *testing.T) {
	a, _, id := pair(t)
	keyPEM, _ := os.ReadFile(os.Getenv("BINDNET_TEST_SSHD_KEY"))
	key, err := ssh.ParsePrivateKey(keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	echoed := func(write func(string), wait func(n int)) string {
		var times []time.Duration
		for i := range 520 {
			started := time.Now()
			write("x")
			wait(i + 1)
			if i >= 20 { // aquecimento
				times = append(times, time.Since(started))
			}
			time.Sleep(3 * time.Millisecond)
		}
		slices.Sort(times)
		return fmt.Sprintf("mediana %.2f ms, p95 %.2f ms, max %.2f ms", ms(times[250]), ms(times[475]), ms(times[499]))
	}
	plain := func(address, user string, auth ssh.AuthMethod) string {
		client, err := ssh.Dial("tcp", address, &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{auth}, HostKeyCallback: ssh.InsecureIgnoreHostKey()})
		if err != nil {
			t.Fatal(err)
		}
		defer client.Close()
		session, _ := client.NewSession()
		in, _ := session.StdinPipe()
		out, _ := session.StdoutPipe()
		_ = session.RequestPty("xterm-256color", 24, 80, ssh.TerminalModes{ssh.ECHO: 1})
		_ = session.Shell()
		_, _ = io.WriteString(in, "PS1=; exec cat\n")
		time.Sleep(500 * time.Millisecond)
		one := make([]byte, 4096)
		_, _ = out.Read(one)
		return echoed(func(k string) { _, _ = io.WriteString(in, k) }, func(int) { _, _ = out.Read(one) })
	}
	t.Log("ssh direto ao sshd:      ", plain(os.Getenv("BINDNET_TEST_SSHD"), "ana", ssh.PublicKeys(key)))

	page := a.login(t)
	request, _ := http.NewRequest(http.MethodPut, a.panel.URL+"/api/mesh/pairings/"+id+"/ssh", strings.NewReader(`{"forwardPort":24522}`))
	request.Header = page.headers()
	if response, err := a.panel.Client().Do(request); err != nil || response.StatusCode != http.StatusOK {
		t.Fatal("porta local:", err, response)
	}
	t.Log("ssh pela porta da malha: ", plain("127.0.0.1:24522", "bn-a", ssh.Password(sshPassword)))

	bulk(t, "ssh direto", os.Getenv("BINDNET_TEST_SSHD"), "ana", ssh.PublicKeys(key))
	bulk(t, "ssh pela porta da malha", "127.0.0.1:24522", "bn-a", ssh.Password(sshPassword))

	s := page.open(id, nil).ready()
	s.write("PS1=; exec cat\n")
	time.Sleep(500 * time.Millisecond)
	base := s.received()
	t.Log("terminal do painel:      ", echoed(s.write, func(n int) {
		for s.received() < base+n {
			time.Sleep(20 * time.Microsecond)
		}
	}))
}

// bulk mede a mesma saida de TestThroughputAndLargePaste sem o terminal.
func bulk(t *testing.T, name, address, user string, auth ssh.AuthMethod) {
	client, err := ssh.Dial("tcp", address, &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{auth}, HostKeyCallback: ssh.InsecureIgnoreHostKey()})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	session, _ := client.NewSession()
	_ = session.RequestPty("xterm-256color", 24, 80, ssh.TerminalModes{})
	started := time.Now()
	out, err := session.Output(`head -c 50000000 /dev/zero | tr '\0' x`)
	t.Logf("50 MB por %s: %.0f MB/s (%v)", name, float64(len(out))/1e6/time.Since(started).Seconds(), err)
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }
