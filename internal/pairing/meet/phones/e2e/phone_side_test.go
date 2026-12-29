// Package e2e_test ensaia o telefone verdadeiro (a biblioteca em Rust, pelo exemplo
// phone_probe) contra o backend, sobre uma base descartavel.
package e2e_test

import (
	"bufio"
	"context"
	"encoding/binary"
	"encoding/hex"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
)

// stunAt responde a cada pergunta com o endereco de onde ela veio (so IPv4).
func stunAt(t *testing.T) string {
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		packet := make([]byte, 100)
		for {
			size, from, err := conn.ReadFromUDP(packet)
			if err != nil || size < 20 {
				return
			}
			reply := append([]byte{1, 1, 0, 12}, packet[4:20]...)
			reply = append(reply, 0, 0x20, 0, 8, 0, 1)
			reply = binary.BigEndian.AppendUint16(reply, uint16(from.Port)^0x2112)
			for i, b := range from.IP.To4() {
				reply = append(reply, b^packet[4+i])
			}
			_, _ = conn.WriteToUDP(reply, from)
		}
	}()
	return conn.LocalAddr().String()
}

// phone corre o lado do telefone verdadeiro (a biblioteca em Rust) e devolve a porta local
// e o segredo dela; nil se em wait nao abriu nenhuma.
func phone(t *testing.T, address, key, hello string, wait time.Duration) func() net.Conn {
	ctx, stop := context.WithCancel(context.Background())
	command := exec.CommandContext(ctx, os.Getenv("BINDNET_PHONE_PROBE"), address, key, hello)
	out, err := command.StdoutPipe()
	if err != nil || command.Start() != nil {
		t.Fatal("o ensaio do telefone nao arrancou", err)
	}
	t.Cleanup(func() { stop(); _ = command.Wait() })
	said := make(chan []string, 1)
	go func() {
		line, _ := bufio.NewReader(out).ReadString('\n')
		said <- strings.Fields(line)
	}()
	select {
	case fields := <-said:
		if len(fields) != 3 || fields[0] != "porta" {
			t.Log("telefone:", fields)
			return nil
		}
		token, _ := hex.DecodeString(fields[2])
		return func() net.Conn {
			conn, err := net.Dial("tcp", "127.0.0.1:"+fields[1])
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { conn.Close() })
			_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
			_, _ = conn.Write(token)
			return conn
		}
	case <-time.After(wait):
		stop()
		return nil
	}
}

func get(t *testing.T, conn net.Conn, path string, sign *model.Pairing, upgrade string) *http.Response {
	request, _ := http.NewRequest(http.MethodGet, "http://"+netaddr.DirectDomain+"/_bindnet/pairing"+path, nil)
	if sign != nil {
		protocol.SignRequest(request.Header, *sign, http.MethodGet, "/api/mesh/pairing"+path, nil)
	}
	if upgrade != "" {
		request.Header.Set("Connection", "Upgrade")
		request.Header.Set("Upgrade", upgrade)
	}
	if err := request.Write(conn); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), request)
	if err != nil {
		t.Fatal(path, err)
	}
	return response
}
