package behind

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"time"

	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reach"
	"bindnet/backend/internal/pairing/reverse"
)

// greet abre a ligacao e diz quem este no e. Vai em claro, como a busca: nada disto e
// segredo, e ainda nao ha com que o cifrar.
func greet(ctx context.Context, address string, hello reverse.Hello) (net.Conn, error) {
	dialing, cancel := context.WithTimeout(ctx, reach.Wait)
	defer cancel()
	conn, err := reach.Dial(dialing, "tcp", address)
	if err != nil {
		return nil, err
	}
	_ = conn.SetDeadline(time.Now().Add(helloWait))
	request, err := http.NewRequest(http.MethodGet, "http://"+netaddr.DirectDomain+apiPrefix+announcePath, nil)
	if err != nil {
		conn.Close()
		return nil, err
	}
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", announceName)
	reader := bufio.NewReader(conn)
	if err = request.Write(conn); err == nil {
		var response *http.Response
		if response, err = http.ReadResponse(reader, request); err == nil && response.StatusCode != http.StatusSwitchingProtocols {
			err = errors.New("o outro Bindnet não recebe anúncios: " + response.Status)
		}
	}
	if err == nil {
		var text []byte
		text, _ = json.Marshal(hello)
		_, err = conn.Write(text)
	}
	if err != nil {
		conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return buffered{reader, conn}, nil
}

type buffered struct {
	*bufio.Reader
	net.Conn
}

func (b buffered) Read(p []byte) (int, error) { return b.Reader.Read(p) }
