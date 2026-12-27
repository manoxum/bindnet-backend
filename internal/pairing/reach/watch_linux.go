package reach

import (
	"net"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// watched troca de limite conforme o que falta entregar.
type watched struct {
	*net.TCPConn
	mu   sync.Mutex
	sent int // desde que se soube tudo entregue
	busy bool
}

func watch(conn net.Conn) net.Conn {
	tcp, ok := conn.(*net.TCPConn)
	if !ok {
		return conn
	}
	w := &watched{TCPConn: tcp}
	w.limit(calm)
	return w
}

func (w *watched) Write(p []byte) (int, error) {
	w.mu.Lock()
	if w.sent += len(p); w.sent > roomy && !w.busy {
		w.busy = true
		w.limit(busy)
		go w.guard()
	}
	w.mu.Unlock()
	return w.TCPConn.Write(p)
}

// guard acompanha a ligacao enquanto ha muito por entregar. Fecha-a se o que saiu
// ficar por confirmar durante calm; quem so nao tem espaco continua a confirmar.
func (w *watched) guard() {
	heard := time.Now()
	for {
		time.Sleep(time.Second)
		info, ok := w.info()
		switch {
		case !ok: // ja fechada
			return
		case info.Unacked == 0 && info.Notsent_bytes == 0:
			w.mu.Lock()
			w.sent, w.busy = 0, false
			w.limit(calm)
			w.mu.Unlock()
			return
		case info.Unacked == 0 || info.Last_ack_recv < 1500:
			heard = time.Now()
		case time.Since(heard) >= calm:
			_ = w.TCPConn.SetLinger(0) // o que ficou por entregar ja nao chega
			_ = w.TCPConn.Close()
			return
		}
	}
}

func (w *watched) info() (info *unix.TCPInfo, ok bool) {
	w.control(func(fd int) {
		var err error
		info, err = unix.GetsockoptTCPInfo(fd, unix.IPPROTO_TCP, unix.TCP_INFO)
		ok = err == nil
	})
	return info, ok
}

func (w *watched) limit(value time.Duration) {
	w.control(func(fd int) {
		_ = unix.SetsockoptInt(fd, unix.IPPROTO_TCP, unix.TCP_USER_TIMEOUT, int(value.Milliseconds()))
	})
}

func (w *watched) control(act func(fd int)) {
	if raw, err := w.TCPConn.SyscallConn(); err == nil {
		_ = raw.Control(func(fd uintptr) { act(int(fd)) })
	}
}
