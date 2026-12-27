package protocol

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/lan"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/signing"
)

// HeaderMedia diz que meios novos quem pergunta conhece. Um Bindnet anterior
// a internet direta deitava fora a lista inteira ao ver um nome novo, por isso
// so se lhe anuncia o que ele conhece.
const (
	HeaderMedia = "X-Bindnet-Media"
	MediaKnown  = "p2p"
)

// PeerError e uma resposta HTTP de erro do outro no (o status decide se o
// emparelhamento acabou do outro lado: 401/403/404/410).
type PeerError struct {
	Status  int
	Message string
	// Final: a recusa e mesmo do outro no e vale por qualquer caminho.
	Final bool
}

func (e *PeerError) Error() string {
	return fmt.Sprintf("o outro Bindnet respondeu %d: %s", e.Status, e.Message)
}

// PeerGone informa se o outro lado ja nao reconhece o emparelhamento. A recusa nao
// vem assinada: so conta enquanto o pedido esta pendente, nunca depois de ativo.
func PeerGone(err error) bool {
	var refused *PeerError
	if !errors.As(err, &refused) {
		return false
	}
	switch refused.Status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound, http.StatusGone:
		return true
	}
	return false
}

var httpClient = &http.Client{
	Timeout: 15 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

// CallChannel faz um pedido a um canal de p; com chave partilhada assina-o.
func CallChannel(ctx context.Context, channel, panelPort, method, suffix string, body any, p model.Pairing, out any) error {
	base := netaddr.Base(channel, panelPort)
	if base == "" {
		return fmt.Errorf("canal inválido: %s", channel)
	}
	return CallBase(ctx, nil, base, method, suffix, body, p, out)
}

// CallBase faz o mesmo com o endereco da API ja escolhido; over, quando existe,
// e quem leva o pedido. Com chave, a rede local vai selada (ver lan.Seal) e out so
// se preenche com uma resposta assinada pelo outro no.
func CallBase(ctx context.Context, over http.RoundTripper, base, method, suffix string, body any, p model.Pairing, out any) error {
	client := *httpClient
	client.Transport = over
	var config *tls.Config
	if over == nil {
		sealed, checked, transport, err := lan.Seal(p, base)
		if err != nil {
			return err
		}
		if base, config = sealed, checked; config != nil {
			client.Transport = transport
		}
	}
	var payload []byte
	if body != nil {
		var err error
		if payload, err = json.Marshal(body); err != nil {
			return err
		}
	}
	request, err := http.NewRequestWithContext(ctx, method, base+suffix, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	toDirect(request, config != nil)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(HeaderMedia, MediaKnown)
	if p.SharedKey != "" {
		SignRequest(request.Header, p, method, signedPrefix+suffix, payload)
	}
	response, err := client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if err != nil {
		return err
	}
	if response.StatusCode >= 300 {
		return &PeerError{Status: response.StatusCode, Message: strings.TrimSpace(string(data)), Final: Final(response, p.ID)}
	}
	status, _ := out.(*StatusMessage)
	if out == nil || len(data) == 0 && (status == nil || p.SharedKey == "") {
		return nil
	}
	if p.SharedKey != "" {
		if err := CheckAnswer(response.Header, p, signedPrefix+suffix, request.Header.Get(signing.HeaderProof), data); err != nil {
			return fmt.Errorf("resposta do outro Bindnet sem assinatura válida: %w", err)
		}
	}
	if err := json.Unmarshal(data, out); err != nil {
		return err
	}
	if status != nil {
		status.Authenticated = p.SharedKey != ""
	}
	return nil
}
