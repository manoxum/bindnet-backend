package tracecapture

import (
	"bufio"
	"io"
	"net"
	"net/http"
)

// response conta o estado e os bytes sem mudar o que a ligacao sabe fazer
// (Hijack, Flush, sendfile).
type response struct {
	http.ResponseWriter
	status int
	bytes  int64
	// upgraded corre quando a ligacao passa a ser um tunel.
	upgraded func()
	hijacked bool
}

func (w *response) WriteHeader(status int) {
	if w.status == 0 && status >= 200 {
		w.status = status
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *response) Write(data []byte) (int, error) {
	n, err := w.ResponseWriter.Write(data)
	w.bytes += int64(n)
	return n, err
}

func (w *response) ReadFrom(source io.Reader) (int64, error) {
	n, err := io.Copy(w.ResponseWriter, source)
	w.bytes += n
	return n, err
}

func (w *response) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *response) Flush() { _ = http.NewResponseController(w.ResponseWriter).Flush() }

func (w *response) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	conn, buffer, err := http.NewResponseController(w.ResponseWriter).Hijack()
	if err == nil {
		w.hijacked = true
		w.upgraded()
	}
	return conn, buffer, err
}
