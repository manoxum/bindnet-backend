package via

import (
	"encoding/json"
	"errors"
	"io"
	"net/netip"
	"regexp"
	"time"

	"bindnet/backend/internal/pairing/bindnetid"
)

const (
	path    = "/via"
	upgrade = "bindnet-via"
	// maxHops: nos que ainda podem perguntar a outros, depois do primeiro.
	maxHops = 2
	maxLine = 512
	// Cada no da menos tempo ao seguinte do que tem, para a resposta chegar atras.
	askWait  = 12 * time.Second
	lessEach = 3 * time.Second
	lineWait = 5 * time.Second
)

// ask e a pergunta «conheces este ID?», e answer a resposta. Depois dela, o mesmo fio leva
// o QUIC entre quem procura e o procurado.
type ask struct {
	Want string `json:"want"`
	// At e por onde a internet ve quem procura; vazio se nao o sabe.
	At    netip.AddrPort `json:"at,omitzero"`
	Hops  int            `json:"hops"`
	Nonce string         `json:"nonce"`
}

type answer struct {
	Found bool           `json:"found"`
	At    netip.AddrPort `json:"at,omitzero"`
}

var (
	errLine  = errors.New("mensagem inválida")
	nonceful = regexp.MustCompile(`^[0-9a-f]{32}$`)
)

// clean confere o que veio de outro no.
func (a *ask) clean() error {
	id, ok := bindnetid.Parse(a.Want)
	if !ok || !nonceful.MatchString(a.Nonce) || a.Hops < 0 {
		return errLine
	}
	a.Want, a.Hops = id, min(a.Hops, maxHops)
	return nil
}

func say(stream io.Writer, value any) error {
	line, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = stream.Write(append(line, '\n'))
	return err
}

// hear le uma linha, octeto a octeto: o que vem a seguir ja e de quem fica com o fio.
// Passado wait sem ela, fecha-o.
func hear(stream io.ReadWriteCloser, wait time.Duration, value any) error {
	limit := time.AfterFunc(wait, func() { _ = stream.Close() })
	defer limit.Stop()
	line, one := make([]byte, 0, 128), make([]byte, 1)
	for len(line) < maxLine {
		if _, err := io.ReadFull(stream, one); err != nil {
			return err
		}
		if one[0] == '\n' {
			return json.Unmarshal(line, value)
		}
		line = append(line, one[0])
	}
	return errLine
}
