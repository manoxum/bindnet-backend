package channel

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"bindnet/backend/internal/pairing"
)

// body conta o que do ficheiro ja foi lido para enviar.
type body struct {
	io.Reader
	size int64
	read atomic.Int64
}

func (b *body) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	b.read.Add(int64(n))
	return n, err
}

// PeerRequest assina e envia um pedido ao outro no, tentando os caminhos por
// ordem. Uma resposta 4xx encerra a tentativa (os outros caminhos levam ao
// mesmo no). Sem resposta passa-se ao caminho seguinte, exceto num envio que
// saiu inteiro: o outro no pode te-lo guardado, e ficava la duas vezes.
func (p *Channel) PeerRequest(ctx context.Context, pr pairing.Pairing, method, suffix string, query url.Values, sigBody []byte, open func() (io.Reader, int64, error)) (*http.Response, error) {
	var failures []string
	for path := range p.Pairing.PeerPaths(ctx, pr) {
		var sending *body
		if open != nil {
			reader, size, err := open()
			if err != nil {
				return nil, err
			}
			sending = &body{Reader: reader, size: size}
		}
		var sent pairing.Sent
		resp, err := p.attempt(sent.Watch(ctx), pr, path, method, suffix, query, sigBody, sending)
		if sending != nil {
			if file, ok := sending.Reader.(io.Closer); ok {
				file.Close()
			}
		}
		again := method == http.MethodGet || !sent.Maybe() || sending != nil && sending.read.Load() < sending.size
		// Sem resposta ou com um erro do servidor, este caminho fica para o fim, mesmo
		// que agora nao se possa repetir: o proximo envio ja nao cai nele.
		if ctx.Err() == nil && (err != nil || resp.StatusCode >= 500) {
			path.Missed()
		}
		switch {
		case err == nil && (resp.StatusCode < 500 || !again):
			return resp, nil
		case err == nil:
			failures = append(failures, fmt.Sprintf("respondeu %d", resp.StatusCode))
			resp.Body.Close()
			continue
		case !again:
			return nil, fmt.Errorf("%w (%v)", pairing.ErrMaybeDone, err)
		}
		failures = append(failures, err.Error())
	}
	if len(failures) == 0 {
		return nil, pairing.NoPath(pr)
	}
	return nil, fmt.Errorf("o outro Bindnet não respondeu (%s)", strings.Join(failures, "; "))
}

func (p *Channel) attempt(ctx context.Context, pr pairing.Pairing, path pairing.Path, method, suffix string, query url.Values, sigBody []byte, sending *body) (*http.Response, error) {
	// Sem tempo-limite (um ficheiro de 128 MB demora): o contexto manda. Transport
	// direto, e nao um cliente: um redirecionamento nunca se segue.
	target := path.Base + suffix
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, method, target, nil)
	if err != nil {
		return nil, err
	}
	if sending != nil {
		req.Body, req.ContentLength = io.NopCloser(sending), sending.size
		req.Header.Set("Content-Type", "application/octet-stream")
	}
	ts := time.Now().Unix()
	req.Header.Set(pairing.HeaderPairingID, pr.ID)
	req.Header.Set(pairing.HeaderTimestamp, strconv.FormatInt(ts, 10))
	req.Header.Set(pairing.HeaderSignature, pairing.Sign(pr.SharedKey, method, "/api/mesh/pairing"+suffix, ts, sigBody))
	return path.Over.RoundTrip(req)
}

func refused(resp *http.Response) error {
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	return fmt.Errorf("o outro Bindnet recusou (%d): %s", resp.StatusCode, strings.TrimSpace(string(data)))
}
