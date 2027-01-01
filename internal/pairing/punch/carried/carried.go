// Package carried leva pacotes por dentro de um fluxo de bytes: e o que deixa o mesmo QUIC
// do furo correr atraves de outros nos, quando nao ha caminho direto. Quem esta pelo meio so
// ve esses pacotes, ja cifrados.
package carried

import (
	"bufio"
	"encoding/binary"
	"io"
	"net"
	"sync"
	"time"
)

// most: maior do que qualquer pacote QUIC; acima disso o fluxo nao e nosso.
const most = 2048

// Far e o endereco de quem esta do outro lado: nao ha outro.
var Far net.Addr = far{}

type far struct{}

func (far) Network() string { return "malha" }
func (far) String() string  { return "malha" }

// Conn e um net.PacketConn com um so correspondente.
type Conn struct {
	stream io.ReadWriteCloser
	in     *bufio.Reader

	writing sync.Mutex
	out     []byte
	once    sync.Once
}

// New passa a ser dono de stream.
func New(stream io.ReadWriteCloser) *Conn {
	return &Conn{stream: stream, in: bufio.NewReaderSize(stream, 16<<10)}
}

func (c *Conn) ReadFrom(b []byte) (int, net.Addr, error) {
	var head [2]byte
	if _, err := io.ReadFull(c.in, head[:]); err != nil {
		return 0, nil, net.ErrClosed
	}
	size := int(binary.BigEndian.Uint16(head[:]))
	if size == 0 || size > most {
		_ = c.Close()
		return 0, nil, net.ErrClosed
	}
	kept := min(size, len(b))
	if _, err := io.ReadFull(c.in, b[:kept]); err != nil {
		return 0, nil, net.ErrClosed
	}
	if _, err := c.in.Discard(size - kept); err != nil {
		return 0, nil, net.ErrClosed
	}
	return kept, Far, nil
}

func (c *Conn) WriteTo(b []byte, _ net.Addr) (int, error) {
	if len(b) == 0 || len(b) > most {
		return 0, io.ErrShortWrite
	}
	c.writing.Lock()
	defer c.writing.Unlock()
	c.out = append(binary.BigEndian.AppendUint16(c.out[:0], uint16(len(b))), b...)
	if _, err := c.stream.Write(c.out); err != nil {
		return 0, net.ErrClosed
	}
	return len(b), nil
}

func (c *Conn) Close() (err error) { c.once.Do(func() { err = c.stream.Close() }); return err }

func (c *Conn) LocalAddr() net.Addr { return Far }

// Os prazos sao os do QUIC; o fluxo acaba fechando-o.
func (c *Conn) SetDeadline(time.Time) error      { return nil }
func (c *Conn) SetReadDeadline(time.Time) error  { return nil }
func (c *Conn) SetWriteDeadline(time.Time) error { return nil }
