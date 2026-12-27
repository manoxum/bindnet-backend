package projects

import (
	"context"
	"crypto/subtle"
	"io"
	"net"
	"regexp"
	"strconv"
	"time"

	"bindnet/backend/internal/projects/rules"
)

// Beacon e a prova de que o programa de computador corre nesta maquina: ele
// atende na ponte do Bindnet e escreve ali o mesmo segredo que mandou pela API.
// Sem isto, o programa de outro computador ligado a este Bindnet publicaria
// portas que aqui sao de outra coisa.
type Beacon struct {
	Port   int    `json:"port"`
	Secret string `json:"secret"`
}

var beaconSecret = regexp.MustCompile(`^[0-9a-f]{48}$`)

func (b Beacon) valid() bool {
	return rules.ValidRelayPort(b.Port) && beaconSecret.MatchString(b.Secret)
}

// proven liga a ponte e compara o que la se escreve com o segredo.
func (b Beacon) proven(ctx context.Context, bridge string) bool {
	if !b.valid() {
		return false
	}
	conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(bridge, strconv.Itoa(b.Port)))
	if err != nil {
		return false
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
	answer := make([]byte, len(b.Secret))
	if _, err := io.ReadFull(conn, answer); err != nil {
		return false
	}
	return subtle.ConstantTimeCompare(answer, []byte(b.Secret)) == 1
}
