package greet

import (
	"context"
	"io"
	"net"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/sealed"
)

// Prove faz o TLS dos dois nos por dentro da ligacao: so o no emparelhado tem o certificado.
func Prove(p model.Pairing, wait time.Duration, open func(context.Context, model.Pairing) (io.ReadWriteCloser, error)) error {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	var once sealed.Lines
	line, err := once.To(p, "prove", func(ctx context.Context) (net.Conn, error) {
		stream, err := open(ctx, p)
		if err != nil {
			return nil, err
		}
		return sealed.Stream(stream), nil
	})
	if err != nil {
		return err
	}
	conn, err := line.Dial(ctx)
	if err != nil {
		return err
	}
	return conn.Close()
}
