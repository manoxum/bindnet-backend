// faketelnet_test.go simula o firmware do router para os ensaios: nunca se
// liga a um router verdadeiro.
package huawei

import (
	"bufio"
	"net"
	"strconv"
	"strings"
	"testing"
)

// fakeRouter aceita uma ligação Telnet, pede utilizador/senha e responde aos
// comandos pelo texto em responses (sem o prompt final, que é sempre acrescentado).
func fakeRouter(t *testing.T, username, password string, responses map[string]string) (host string, port int) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	t.Cleanup(func() { listener.Close() })

	// Cada operação do Connector fecha a sessão no fim e abre outra para a
	// seguinte - o router falso tem de aceitar várias ligações, uma de cada vez.
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			serveFakeRouter(conn, username, password, responses)
			conn.Close()
		}
	}()

	host, portText, _ := net.SplitHostPort(listener.Addr().String())
	port, _ = strconv.Atoi(portText)
	return host, port
}

func serveFakeRouter(conn net.Conn, username, password string, responses map[string]string) {
	reader := bufio.NewReader(conn)
	_, _ = conn.Write([]byte(usernamePrompt))
	gotUser := readLine(reader)
	_, _ = conn.Write([]byte(passwordPrompt))
	gotPassword := readLine(reader)
	if gotUser != username || gotPassword != password {
		_, _ = conn.Write([]byte(loginFailed + "\n"))
		return
	}
	_, _ = conn.Write([]byte(promptMarker))
	for {
		command := readLine(reader)
		if command == "" {
			return
		}
		response, known := matchResponse(responses, command)
		if !known {
			response = errorMarker + " comando não esperado pelo router falso\n"
		}
		_, _ = conn.Write([]byte(response + promptMarker))
	}
}

// matchResponse aceita tanto a chave exata como um prefixo (para "add wifi
// filter mac <mac>", cuja parte variável o ensaio não quer repetir na chave).
func matchResponse(responses map[string]string, command string) (string, bool) {
	if response, ok := responses[command]; ok {
		return response, true
	}
	for prefix, response := range responses {
		if strings.HasSuffix(prefix, "*") && strings.HasPrefix(command, strings.TrimSuffix(prefix, "*")) {
			return response, true
		}
	}
	return "", false
}

func readLine(reader *bufio.Reader) string {
	line, err := reader.ReadString('\n')
	if err != nil {
		return strings.TrimRight(line, "\r\n")
	}
	return strings.TrimRight(line, "\r\n")
}
