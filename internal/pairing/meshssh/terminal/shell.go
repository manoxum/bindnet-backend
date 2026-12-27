package terminal

import (
	"context"
	"io"
	"net"
	"time"

	"golang.org/x/crypto/ssh"

	"bindnet/backend/internal/pairing/meshssh/hostkeys"
	"bindnet/backend/internal/pairing/meshssh/terminal/flow"
	"bindnet/backend/internal/pairing/model"
)

const (
	// O gateway do outro no da 20 s ao aperto de mao.
	handshakeLimit = 25 * time.Second
	terminalType   = "xterm-256color"
	// IUTF8 (RFC 8160): apagar um caracter acentuado apaga-o inteiro.
	modeUTF8 = 42
)

// shell e a sessao SSH ja aberta.
type shell struct {
	client  *ssh.Client
	session *ssh.Session
	stdin   io.WriteCloser
}

// connect abre a sessao SSH no outro no: tunel aprovado pelo dono, chave do
// anfitriao conferida, conta dedicada e pseudo-terminal, por esta ordem.
func (v *visit) connect(ctx context.Context, p model.Pairing, request flow.Request) (*shell, error) {
	stream, announced, err := v.Dial(ctx, p)
	if err != nil {
		return nil, err
	}
	// Fechar o tunel desbloqueia tudo o que estiver a espera dele.
	context.AfterFunc(ctx, func() { _ = stream.Close() })
	slow := time.AfterFunc(handshakeLimit, func() { _ = stream.Close() })
	defer slow.Stop()
	conn, channels, requests, err := ssh.NewClientConn(tunnel{stream}, p.PeerName, &ssh.ClientConfig{
		User:              request.Username,
		Auth:              []ssh.AuthMethod{ssh.Password(request.Password)},
		HostKeyCallback:   hostkeys.Peer(ctx, v.DB, p.ID, announced, request.TrustKey),
		HostKeyAlgorithms: []string{ssh.KeyAlgoED25519}, // a unica que o gateway tem
	})
	if err != nil {
		_ = stream.Close()
		return nil, err
	}
	client := ssh.NewClient(conn, channels, requests)
	opened, err := v.start(client, request)
	if err != nil {
		_ = client.Close()
		return nil, err
	}
	return opened, nil
}

func (v *visit) start(client *ssh.Client, request flow.Request) (*shell, error) {
	session, err := client.NewSession()
	if err != nil {
		return nil, err
	}
	stdin, err := session.StdinPipe()
	if err != nil {
		return nil, err
	}
	session.Stdout, session.Stderr = v.output, v.output
	modes := ssh.TerminalModes{ssh.ECHO: 1, modeUTF8: 1, ssh.TTY_OP_ISPEED: 115200, ssh.TTY_OP_OSPEED: 115200}
	if err := session.RequestPty(terminalType, request.Rows, request.Columns, modes); err != nil {
		return nil, err
	}
	if err := session.Shell(); err != nil {
		return nil, err
	}
	return &shell{client: client, session: session, stdin: stdin}, nil
}

// tunnel da ao fluxo assinado a forma de net.Conn que a biblioteca SSH pede. Os
// prazos ficam a cargo de quem fecha o fluxo.
type tunnel struct{ io.ReadWriteCloser }

func (tunnel) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (tunnel) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (tunnel) SetDeadline(time.Time) error      { return nil }
func (tunnel) SetReadDeadline(time.Time) error  { return nil }
func (tunnel) SetWriteDeadline(time.Time) error { return nil }
