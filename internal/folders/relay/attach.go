package relay

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
)

// Upgrade e o nome do protocolo no pedido HTTP.
const Upgrade = "bindnet-folder"

var (
	ErrClosed = errors.New("o programa Bindnet não está aberto no outro computador")
	ErrGone   = errors.New("esta partilha já não existe")
)

// Hand deixa uma ligacao ja aberta ao outro no a espera do programa e devolve o
// bilhete dela.
func (r *Relay) Hand(one *Stream, peer io.ReadWriteCloser) string {
	ticket := r.park(&waiting{stream: one, peer: peer})
	time.AfterFunc(TicketLife, func() {
		if r.take(ticket) != nil {
			peer.Close()
			r.Finish(one)
		}
	})
	return ticket
}

// Serve atende o outro no: chama o programa deste computador (wake) e junta-os.
// O outro so recebe a resposta quando ha quem o atenda.
func (r *Relay) Serve(w http.ResponseWriter, request *http.Request, one *Stream, wake func()) error {
	agent, err := r.call(request.Context(), one, wake)
	if err != nil {
		r.Finish(one)
		return err
	}
	peer, err := hijack(w)
	if err != nil {
		agent.Close()
		r.Finish(one)
		return nil
	}
	r.carry(one, agent, peer)
	return nil
}

func (r *Relay) call(ctx context.Context, one *Stream, wake func()) (io.ReadWriteCloser, error) {
	w := &waiting{stream: one, taken: make(chan io.ReadWriteCloser, 1)}
	ticket := r.park(w)
	wake()
	err := ErrClosed
	select {
	case agent := <-w.taken:
		if agent != nil {
			return agent, nil
		}
	case <-one.ctx.Done():
		err = ErrGone
	case <-ctx.Done():
		err = ctx.Err()
	case <-time.After(TicketLife):
	}
	if r.take(ticket) == nil { // alguem o levou mesmo agora: ja nao serve
		go func() {
			if agent := <-w.taken; agent != nil {
				agent.Close()
			}
		}()
	}
	return nil, err
}

// Attach entrega ao programa a ligacao do bilhete.
func (r *Relay) Attach(w http.ResponseWriter, request *http.Request, ticket string) {
	if !Upgrading(w, request) {
		return
	}
	parked := r.take(ticket)
	if parked == nil {
		http.Error(w, "bilhete inválido", http.StatusForbidden)
		return
	}
	agent, err := hijack(w)
	switch {
	case parked.peer == nil:
		if err != nil {
			agent = nil
		}
		parked.taken <- agent
	case err != nil:
		parked.peer.Close()
		r.Finish(parked.stream)
	default:
		r.carry(parked.stream, agent, parked.peer)
	}
}

// Upgrading confere que o pedido e para uma ligacao destas.
func Upgrading(w http.ResponseWriter, r *http.Request) bool {
	if strings.EqualFold(r.Header.Get("Upgrade"), Upgrade) {
		return true
	}
	http.Error(w, "pedido inválido", http.StatusBadRequest)
	return false
}

type raw struct {
	io.Reader
	io.WriteCloser
}

func hijack(w http.ResponseWriter) (io.ReadWriteCloser, error) {
	conn, buffered, err := http.NewResponseController(w).Hijack()
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	if _, err := io.WriteString(conn, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: "+Upgrade+"\r\nConnection: Upgrade\r\n\r\n"); err != nil {
		conn.Close()
		return nil, err
	}
	return raw{buffered.Reader, conn}, nil
}
