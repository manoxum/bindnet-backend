package protocol

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/reach"
	"bindnet/backend/internal/pairing/signing"
)

// Upgrade abre, por um canal, uma ligacao de bytes ate ao outro no: um GET
// assinado a /{id}{suffix} que muda de protocolo.
func Upgrade(ctx context.Context, channel, panelPort string, p model.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	base := netaddr.Base(channel, panelPort)
	if base == "" {
		return nil, fmt.Errorf("canal inválido: %s", channel)
	}
	return UpgradeAt(ctx, base, p, suffix, name, patience)
}

// UpgradeAt faz o mesmo com o endereco da API ja escolhido. Na rede local (http)
// ha pouco tempo para ligar: o endereco acabou de responder, ou nao serve.
func UpgradeAt(ctx context.Context, base string, p model.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	limit := connectWait
	if strings.HasPrefix(base, "http://") {
		limit = reach.Wait
	}
	dial := func(ctx context.Context, network, address string) (net.Conn, error) {
		ctx, cancel := context.WithTimeout(ctx, limit)
		defer cancel()
		return reach.Dial(ctx, network, address)
	}
	stream, _, err := upgrade(ctx, base, dial, p, suffix, name, patience)
	return stream, err
}

// connectWait: quanto o gateway tem para abrir a ligacao, e depois o TLS.
const connectWait = 5 * time.Second

// UpgradeOver faz o mesmo por uma ligacao ja aberta ao canal direto do outro no.
func UpgradeOver(ctx context.Context, conn net.Conn, p model.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, error) {
	stream, _, err := UpgradeOverResponse(ctx, conn, p, suffix, name, patience)
	return stream, err
}

// UpgradeOverResponse serve a quem tambem precisa dos cabecalhos da resposta.
func UpgradeOverResponse(ctx context.Context, conn net.Conn, p model.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, *http.Response, error) {
	once := func(context.Context, string, string) (net.Conn, error) { return conn, nil }
	stream, response, err := upgrade(ctx, "http://"+netaddr.DirectDomain+"/_bindnet/pairing", once, p, suffix, name, patience)
	if err != nil {
		conn.Close()
	}
	return stream, response, err
}

type dialer = func(ctx context.Context, network, address string) (net.Conn, error)

func upgrade(ctx context.Context, base string, dial dialer, p model.Pairing, suffix, name string, patience time.Duration) (io.ReadWriteCloser, *http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/"+p.ID+suffix, nil)
	if err != nil {
		return nil, nil, err
	}
	netaddr.ApplyHost(request)
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", name)
	timestamp := time.Now().Unix()
	request.Header.Set(signing.HeaderPairingID, p.ID)
	request.Header.Set(signing.HeaderChallenge, signing.NewChallenge())
	request.Header.Set(signing.HeaderTimestamp, strconv.FormatInt(timestamp, 10))
	request.Header.Set(signing.HeaderSignature, signing.Sign(p.SharedKey, http.MethodGet, "/api/mesh/pairing/"+p.ID+suffix, timestamp, nil))
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DisableKeepAlives:     true,
			DialContext:           dial,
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
		signing.SettleRefusal(response, request.Header, p.ID, p.SharedKey)
		return nil, nil, &PeerError{Status: response.StatusCode, Message: strings.TrimSpace(string(data)), Final: Final(response, p.ID)}
	}
	stream, ok := response.Body.(io.ReadWriteCloser)
	if !ok {
		_ = response.Body.Close()
		return nil, nil, errors.New("o canal não suporta esta ligação")
	}
	return stream, response, nil
}
