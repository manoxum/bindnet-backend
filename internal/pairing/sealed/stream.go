package sealed

import (
	"io"
	"net"
	"time"
)

// Upgrade e o protocolo com que se pede, pelo gateway, um fio de bytes ate ao
// canal direto do outro no (GET /{id}/sealed). Por dentro vai o TLS dos dois.
const (
	Upgrade = "bindnet-sealed"
	Suffix  = "/sealed"
)

// Stream faz de ligacao de rede um fio de bytes que ja passou por HTTP.
func Stream(bytes io.ReadWriteCloser) net.Conn { return stream{bytes} }

type stream struct{ io.ReadWriteCloser }

type nowhere struct{}

func (nowhere) Network() string { return "gateway" }
func (nowhere) String() string  { return "gateway" }

// Os prazos sao de quem usa a ligacao: fecha-a quando se cansa.
func (stream) LocalAddr() net.Addr              { return nowhere{} }
func (stream) RemoteAddr() net.Addr             { return nowhere{} }
func (stream) SetDeadline(time.Time) error      { return nil }
func (stream) SetReadDeadline(time.Time) error  { return nil }
func (stream) SetWriteDeadline(time.Time) error { return nil }
