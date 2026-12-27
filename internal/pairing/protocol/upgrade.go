package protocol

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/lan"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reach"
)

// Upgrade abre, por um canal, uma ligacao de bytes ate ao outro no: um GET
// assinado a /{id}{suffix} que muda de protocolo.
func Upgrade(ctx context.Context, channel, panelPort string, p model.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	stream, _, err := UpgradeResponse(ctx, channel, panelPort, p, suffix, name, patience)
	return stream, err
}

// UpgradeResponse e o Upgrade para quem tambem precisa dos cabecalhos da resposta.
func UpgradeResponse(ctx context.Context, channel, panelPort string, p model.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, *http.Response, error) {
	base := netaddr.Base(channel, panelPort)
	if base == "" {
		return nil, nil, fmt.Errorf("canal inválido: %s", channel)
	}
	return upgradeAt(ctx, base, p, suffix, name, patience)
}

// UpgradeAt faz o mesmo com o endereco da API ja escolhido.
func UpgradeAt(ctx context.Context, base string, p model.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	stream, _, err := upgradeAt(ctx, base, p, suffix, name, patience)
	return stream, err
}

// upgradeAt: na rede local (http,
// que lan.Seal passa a https) ha pouco tempo para ligar: o endereco acabou de
// responder, ou nao serve.
func upgradeAt(ctx context.Context, base string, p model.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, *http.Response, error) {
	limit := connectWait
	if strings.HasPrefix(base, "http://") {
		limit = reach.Wait
	}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		return reach.Dial(ctx, network, address)
	}
	base, config, _, err := lan.Seal(p, base)
	if err != nil {
		return nil, nil, err
	}
	return upgrade(ctx, base, dial, config, p, suffix, name, patience)
}

// connectWait: quanto o gateway tem para abrir a ligacao, e depois o TLS.
const connectWait = 5 * time.Second

// UpgradeOver faz o mesmo por uma ligacao ja aberta ao canal direto do outro no.
func UpgradeOver(ctx context.Context, conn net.Conn, p model.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	once := func(context.Context, string, string) (net.Conn, error) { return conn, nil }
	stream, _, err := upgrade(ctx, "http://"+netaddr.DirectDomain+"/_bindnet/pairing", once, nil, p, suffix, name, patience)
	if err != nil {
		conn.Close()
	}
	return stream, err
}

type dialer = func(ctx context.Context, network, address string) (net.Conn, error)

func upgrade(ctx context.Context, base string, dial dialer, config *tls.Config, p model.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, *http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/"+p.ID+suffix, nil)
	if err != nil {
		return nil, nil, err
	}
	toDirect(request, config != nil)
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", name)
	SignRequest(request.Header, p, http.MethodGet, signedPrefix+"/"+p.ID+suffix, nil)
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DisableKeepAlives:     true,
			DialContext:           dial,
			TLSClientConfig:       config,
			TLSHandshakeTimeout:   connectWait,
			ResponseHeaderTimeout: patience,
		},
	}
	response, err := client.Do(request)
	if err != nil {
		return nil, nil, err
	}
	if response.StatusCode != http.StatusSwitchingProtocols {
		defer response.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(response.Body, 2<<10))
		return nil, nil, &PeerError{Status: response.StatusCode, Message: strings.TrimSpace(string(data)), Final: Final(response, p.ID)}
	}
	stream, ok := response.Body.(io.ReadWriteCloser)
	if !ok {
		_ = response.Body.Close()
		return nil, nil, errors.New("o canal não suporta esta ligação")
	}
	return stream, response, nil
}

// toDirect poe o nome do canal direto nos pedidos pela rede local: o endereco do
// pedido e um IP, e o nginx do outro no escolhe o site pelo nome.
func toDirect(request *http.Request, sealed bool) {
	netaddr.ApplyHost(request)
	if sealed {
		request.Host = netaddr.DirectDomain
	}
}
