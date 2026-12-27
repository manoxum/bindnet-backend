package relay

import (
	"context"
	"io"
	"net/http"
)

// arrived e a ligacao de um celular que veio atender, com o meio por onde veio.
type arrived struct {
	io.ReadWriteCloser
	medium string
}

// Await chama o celular dono da pasta, que nao recebe ligacoes, e espera que ele
// abra uma.
func (r *Relay) Await(ctx context.Context, one *Stream, wake func()) (io.ReadWriteCloser, string, error) {
	conn, err := r.call(ctx, one, wake)
	if err != nil {
		return nil, "", err
	}
	if phone, ok := conn.(arrived); ok {
		return phone.ReadWriteCloser, phone.medium, nil
	}
	conn.Close()
	return nil, "", ErrGone
}

// PhoneCalls sao as pastas de um celular a espera de que ele as venha servir, uma
// vez por ligacao.
func (r *Relay) PhoneCalls(pairing string) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	calls := []string{}
	for _, w := range r.waiting {
		if w.taken != nil && !w.stream.Incoming && w.stream.Pairing == pairing {
			calls = append(calls, w.stream.Folder)
		}
	}
	return calls
}

// Answer entrega a ligacao do celular a quem espera por esta pasta; false se
// ninguem espera.
func (r *Relay) Answer(w http.ResponseWriter, one *Stream) bool {
	parked := r.waitingFor(one)
	if parked == nil {
		return false
	}
	conn, err := hijack(w)
	if err != nil {
		parked.taken <- nil
		return true
	}
	parked.taken <- arrived{conn, one.Medium}
	return true
}

func (r *Relay) waitingFor(one *Stream) *waiting {
	r.mu.Lock()
	defer r.mu.Unlock()
	for ticket, w := range r.waiting {
		if w.taken != nil && !w.stream.Incoming && w.stream.Pairing == one.Pairing && w.stream.Folder == one.Folder {
			delete(r.waiting, ticket)
			return w
		}
	}
	return nil
}
