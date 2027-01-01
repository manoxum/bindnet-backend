package punch

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"io"
	"math/big"
	"net"
	"net/netip"
	"sync"
	"time"

	"bindnet/backend/internal/pairing/punch/carried"

	"github.com/quic-go/quic-go"
)

const (
	protocol = "bindnet-meet/1"
	// maxStreams de cada lado: um por fio (ver ways.Tunnels) e alguns pedidos.
	maxStreams = 96
	// alive fica abaixo do tempo com que os NAT esquecem uma porta UDP.
	alive = 15 * time.Second
	gone  = 40 * time.Second
)

// Conn e a ligacao direta entre dois nos. Qualquer dos dois abre fios por ela.
type Conn struct {
	quic    *quic.Conn
	relayed bool
}

// Over faz a mesma ligacao por dentro de um fluxo que passa por outros nos, e fica dona
// dele. dial: e este lado que liga.
func Over(ctx context.Context, stream io.ReadWriteCloser, dial bool) (*Conn, error) {
	packets := carried.New(stream)
	transport := &quic.Transport{Conn: packets}
	// Primeiro o fluxo: o fim do QUIC espera pela leitura, e so o fim do fluxo a solta.
	end := func() { _ = packets.Close(); _ = transport.Close() }
	stop := context.AfterFunc(ctx, func() { _ = packets.Close() })
	defer stop()
	settings := config()
	settings.DisablePathMTUDiscovery = true
	conn, err := func() (*quic.Conn, error) {
		if dial {
			return transport.Dial(ctx, carried.Far, client(), settings)
		}
		certificate, err := server()
		if err != nil {
			return nil, err
		}
		listener, err := transport.Listen(certificate, settings)
		if err != nil {
			return nil, err
		}
		defer listener.Close() // so uma ligacao por fluxo
		return listener.Accept(ctx)
	}()
	if err != nil {
		end()
		return nil, err
	}
	context.AfterFunc(conn.Context(), end)
	return &Conn{conn, true}, nil
}

// Relayed: passa por outros nos da malha; nao ha endereco do outro (Remote e vazio).
func (c *Conn) Relayed() bool { return c.relayed }

// Remote e o endereco do outro no.
func (c *Conn) Remote() netip.AddrPort { return addrPort(c.quic.RemoteAddr()) }

// Done fecha-se quando a ligacao acaba.
func (c *Conn) Done() <-chan struct{} { return c.quic.Context().Done() }

// Close acaba a ligacao e os fios dela.
func (c *Conn) Close() { _ = c.quic.CloseWithError(0, "") }

// Open abre um fio de bytes.
func (c *Conn) Open(ctx context.Context) (net.Conn, error) {
	s, err := c.quic.OpenStreamSync(ctx)
	if err != nil {
		return nil, err
	}
	return stream{s, c.quic}, nil
}

// Accept espera por um fio aberto pelo outro lado.
func (c *Conn) Accept(ctx context.Context) (net.Conn, error) {
	s, err := c.quic.AcceptStream(ctx)
	if err != nil {
		return nil, err
	}
	return stream{s, c.quic}, nil
}

type stream struct {
	*quic.Stream
	conn *quic.Conn
}

func (s stream) LocalAddr() net.Addr  { return s.conn.LocalAddr() }
func (s stream) RemoteAddr() net.Addr { return s.conn.RemoteAddr() }

// Close acaba os dois sentidos; o que ja se escreveu ainda segue.
func (s stream) Close() error {
	s.CancelRead(0)
	return s.Stream.Close()
}

func config() *quic.Config {
	return &quic.Config{HandshakeIdleTimeout: dialWait, MaxIdleTimeout: gone, KeepAlivePeriod: alive,
		MaxIncomingStreams: maxStreams, MaxIncomingUniStreams: -1, MaxStreamReceiveWindow: 4 << 20, MaxConnectionReceiveWindow: 8 << 20}
}

// client nao confere o certificado: aqui ninguem se conhece ainda, e ele so da o cifrado.
// Quem la esta prova-se depois: no emparelhamento, pelo codigo que as pessoas comparam; dai
// em diante, pelo TLS dos dois nos, que vai por dentro (ver sealed).
func client() *tls.Config {
	return &tls.Config{InsecureSkipVerify: true, NextProtos: []string{protocol}, MinVersion: tls.VersionTLS13}
}

var server = sync.OnceValues(func() (*tls.Config, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Unix(0, 0), NotAfter: time.Now().AddDate(10, 0, 0)}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, err
	}
	return &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}, NextProtos: []string{protocol},
		MinVersion: tls.VersionTLS13, SessionTicketsDisabled: true}, nil
})
