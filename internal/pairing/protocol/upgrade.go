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
	"bindnet/backend/internal/pairing/signing"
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
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/"+p.ID+suffix, nil)
	if err != nil {
		return nil, nil, err
	}
	netaddr.ApplyHost(request)
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", name)
	timestamp := time.Now().Unix()
	request.Header.Set(signing.HeaderPairingID, p.ID)
	request.Header.Set(signing.HeaderTimestamp, strconv.FormatInt(timestamp, 10))
	request.Header.Set(signing.HeaderSignature, signing.Sign(p.SharedKey, http.MethodGet, "/api/mesh/pairing/"+p.ID+suffix, timestamp, nil))
	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DisableKeepAlives:     true,
			DialContext:           (&net.Dialer{Timeout: 5 * time.Second}).DialContext,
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
		return nil, nil, &PeerError{Status: response.StatusCode, Message: strings.TrimSpace(string(data))}
	}
	stream, ok := response.Body.(io.ReadWriteCloser)
	if !ok {
		_ = response.Body.Close()
		return nil, nil, errors.New("o canal não suporta esta ligação")
	}
	return stream, response, nil
}
