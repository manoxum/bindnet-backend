// telnet.go é um cliente Telnet mínimo: liga-se, recusa toda a negociação de
// opções (IAC) e troca só texto simples - o suficiente para um firmware de
// router com um menu de linha de comandos. Nunca um shell interativo livre:
// quem usa este ficheiro escreve só os comandos fechados de huawei/.
package routerconn

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strconv"
	"strings"
)

const (
	telnetIAC  = 255
	telnetWILL = 251
	telnetWONT = 252
	telnetDO   = 253
	telnetDONT = 254
)

// ErrTimeout: o router não respondeu como esperado dentro do tempo dado.
var ErrTimeout = errors.New("o router não respondeu a tempo")

// Session é uma ligação Telnet já aberta. Fecha-se sempre ao fim de uma
// operação (ver huawei/connector.go) - nunca fica em cache entre pedidos.
type Session struct {
	conn   net.Conn
	reader *bufio.Reader
}

// Dial abre a ligação com o tempo limite do contexto.
func Dial(ctx context.Context, host string, port int) (*Session, error) {
	dialer := net.Dialer{}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, err
	}
	return &Session{conn: conn, reader: bufio.NewReader(conn)}, nil
}

func (s *Session) Close() error { return s.conn.Close() }

// WriteLine escreve uma linha de comando fechada (CRLF no fim, como o Telnet pede).
func (s *Session) WriteLine(ctx context.Context, line string) error {
	if deadline, ok := ctx.Deadline(); ok {
		_ = s.conn.SetWriteDeadline(deadline)
	}
	_, err := s.conn.Write([]byte(line + "\r\n"))
	return err
}

// ReadUntil lê até o texto acumulado conter algum dos marcadores (ex.: um
// prompt ou "Password:"), ignorando sequências IAC. Devolve ErrTimeout se o
// contexto expirar primeiro.
func (s *Session) ReadUntil(ctx context.Context, markers ...string) (string, error) {
	var text strings.Builder
	for {
		if deadline, ok := ctx.Deadline(); ok {
			_ = s.conn.SetReadDeadline(deadline)
		}
		b, err := s.reader.ReadByte()
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) || isTimeout(err) {
				return text.String(), ErrTimeout
			}
			return text.String(), err
		}
		if b == telnetIAC {
			if err := s.skipOption(ctx); err != nil {
				return text.String(), err
			}
			continue
		}
		text.WriteByte(b)
		for _, marker := range markers {
			if marker != "" && strings.Contains(text.String(), marker) {
				return text.String(), nil
			}
		}
	}
}

// skipOption lê o comando e a opção de uma sequência IAC e recusa-a sempre
// (DONT/WONT) - este cliente não negoceia nenhuma opção Telnet.
func (s *Session) skipOption(ctx context.Context) error {
	if deadline, ok := ctx.Deadline(); ok {
		_ = s.conn.SetReadDeadline(deadline)
	}
	command, err := s.reader.ReadByte()
	if err != nil {
		return err
	}
	if command != telnetWILL && command != telnetWONT && command != telnetDO && command != telnetDONT {
		return nil // IAC IAC ou outro comando sem opção associada - ignora-se.
	}
	option, err := s.reader.ReadByte()
	if err != nil {
		return err
	}
	reply := byte(telnetDONT)
	if command == telnetDO {
		reply = telnetWONT
	}
	_, err = s.conn.Write([]byte{telnetIAC, reply, option})
	return err
}

func isTimeout(err error) bool {
	ne, ok := err.(net.Error)
	return ok && ne.Timeout()
}
