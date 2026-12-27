package live_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
)

func (s *screen) received() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.total
}

// Um browser que nao desenha trava o programa no outro no: nada se acumula aqui.
func TestSlowBrowserHoldsTheProgram(t *testing.T) {
	a, _, id := pair(t)
	s := a.login(t).open(id, nil).ready()
	s.write("PS1=; stty -echo; echo pronto$((1+1))\n")
	s.sees("pronto2")
	s.mu.Lock()
	s.mute = true
	before := s.total
	s.mu.Unlock()
	var start, end runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&start)
	s.write("yes 0123456789012345678901234567890123456789\n")
	time.Sleep(3 * time.Second)
	runtime.GC()
	runtime.ReadMemStats(&end)
	unread := s.received() - before
	grown := (int64(end.HeapAlloc) - int64(start.HeapAlloc)) >> 10
	t.Logf("3 s de saida sem desenhar: %d KB enviados ao browser, memoria viva dos dois nos +%d KB", unread>>10, grown)
	if unread > flow.OutputWindow {
		t.Errorf("enviou %d bytes sem confirmacao", unread)
	}
	if grown > 16<<10 {
		t.Errorf("acumulou %d KB", grown)
	}
	// Volta a desenhar e Ctrl+C responde.
	s.mu.Lock()
	s.mute = false
	s.mu.Unlock()
	s.control(flow.Request{Type: flow.TypeAck, Bytes: unread})
	time.Sleep(200 * time.Millisecond)
	pressed := time.Now()
	s.write("\x03echo livre$((1+1))\n")
	s.sees("livre2")
	t.Logf("Ctrl+C no meio da saida: %d ms", time.Since(pressed).Milliseconds())
}

func TestThroughputAndLargePaste(t *testing.T) {
	a, _, id := pair(t)
	s := a.login(t).open(id, nil).ready()
	s.write("PS1=; stty -echo; echo pronto$((1+1))\n")
	s.sees("pronto2")
	started, before := time.Now(), s.received()
	s.write("head -c 50000000 /dev/zero | tr '\\0' x; echo fim$((1+1))\n")
	s.sees("fim2")
	took := time.Since(started).Seconds()
	t.Logf("50 MB de saida em %.2f s (%.0f MB/s)", took, float64(s.received()-before)/1e6/took)

	// 1 MB colado, com o travao do browser: metade da janela por confirmar.
	const size = 1 << 20
	s.write("stty raw; head -c 1048576 | sha256sum; stty -raw; echo colado$((1+1))\n")
	time.Sleep(300 * time.Millisecond)
	line := strings.Repeat("0123456789abcde\n", 512)
	started = time.Now()
	for sent := 0; sent < size; sent += len(line) {
		for sent-s.taken() > flow.InputWindow/2 {
			time.Sleep(time.Millisecond)
		}
		s.write(line)
	}
	s.sees("colado2")
	t.Logf("1 MB colado em %d ms", time.Since(started).Milliseconds())
	want := sha(strings.Repeat(line, size/len(line)))
	s.sees(want)
}

func (s *screen) taken() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, n := range s.notices {
		if n.Type == flow.TypeTaken {
			total += n.Bytes
		}
	}
	return total
}

// Sem travao, o servidor recusa em vez de guardar tudo.
func TestFloodingInputCloses(t *testing.T) {
	a, _, id := pair(t)
	s := a.login(t).open(id, nil).ready()
	s.write("stty raw -echo; echo pronto$((1+1)); sleep 60\n")
	s.sees("pronto2")
	for range 400 {
		s.write(strings.Repeat("x", 30<<10))
	}
	if end := s.notice(flow.TypeClosed); end.Reason != "protocol" {
		t.Errorf("%+v", end)
	}
}

func sha(text string) string { return fmt.Sprintf("%x", sum(text)) }
