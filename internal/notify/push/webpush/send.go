package webpush

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// ErrGone: o browser desistiu desta inscricao (404 ou 410); e para apagar.
var ErrGone = errors.New("a inscrição já não existe no serviço de push")

// Temporary e uma falha que vale a pena repetir, nunca antes de After.
type Temporary struct {
	Reason string
	After  time.Duration
}

func (t *Temporary) Error() string { return t.Reason }

// Client envia mensagens em nome de uma chave VAPID.
type Client struct {
	http    *http.Client
	key     Key
	contact string
}

// NewClient: contact e o `sub` do VAPID, que o servico de push ve. Tem de ser
// generico, sem nada sobre o dono.
func NewClient(key Key, contact string) *Client {
	return &Client{http: publicHTTP(), key: key, contact: contact}
}

// NewTestClient usa um cliente HTTP dado: so para os testes, que falam com um
// servico de imitacao em 127.0.0.1.
func NewTestClient(key Key, contact string, client *http.Client) *Client {
	return &Client{http: client, key: key, contact: contact}
}

func (c *Client) PublicKey() string { return c.key.Public }

// Send entrega a mensagem ao servico de push, que a guarda no maximo ttl.
func (c *Client) Send(ctx context.Context, sub Subscription, payload []byte, ttl time.Duration, urgent bool) error {
	endpoint, err := url.Parse(sub.Endpoint)
	if err != nil {
		return errEndpoint
	}
	body, err := encrypt(sub, payload)
	if err != nil {
		return err
	}
	authorization, err := c.key.authorization(endpoint, c.contact, time.Now())
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return errEndpoint
	}
	req.Header.Set("Authorization", authorization)
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", strconv.Itoa(int(ttl.Seconds())))
	req.Header.Set("Urgency", "normal")
	if urgent {
		req.Header.Set("Urgency", "high")
	}
	req.Header.Set("User-Agent", "webpush")
	resp, err := c.http.Do(req)
	if errors.Is(err, errAddress) {
		return errAddress
	}
	if err != nil {
		// Sem o erro original: leva o endereco de push, que e um segredo.
		return &Temporary{Reason: "serviço de push inacessível"}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
	return outcome(resp)
}

func outcome(resp *http.Response) error {
	reason := fmt.Sprintf("o serviço de push respondeu %d", resp.StatusCode)
	switch code := resp.StatusCode; {
	case code >= 200 && code < 300:
		return nil
	case code == http.StatusNotFound || code == http.StatusGone:
		return ErrGone
	case code == http.StatusTooManyRequests || code >= 500:
		seconds, _ := strconv.Atoi(resp.Header.Get("Retry-After"))
		return &Temporary{Reason: reason, After: time.Duration(min(max(seconds, 0), 86400)) * time.Second}
	default:
		return errors.New(reason)
	}
}
