package byid

import (
	"encoding/json"
	"io"
	"net"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/reverse"
)

const (
	stepWait = 20 * time.Second // cobre a espera por uma resposta que contradiga
	maxSaid  = 4 << 10
)

// said e cada passo da apresentacao.
type said struct {
	Want  string        `json:"want,omitempty"`
	Hello reverse.Hello `json:"hello,omitzero"`
	// Seeking: tambem eu procuro o teu ID, e vou abrir o meu fio.
	Seeking bool `json:"seeking,omitempty"`
}

type line struct {
	net.Conn
	out *json.Encoder
	in  *json.Decoder
}

func wrap(stream net.Conn) line {
	_ = stream.SetDeadline(time.Now().Add(stepWait))
	return line{stream, json.NewEncoder(stream), json.NewDecoder(io.LimitReader(stream, 4*maxSaid))}
}

func (l line) hear() (s said, ok bool) {
	ok = l.in.Decode(&s) == nil && (s.Hello.Fingerprint == "" || protocol.FingerprintPattern.MatchString(s.Hello.Fingerprint))
	s.Hello.NodeName = model.CleanName(s.Hello.NodeName)
	return s, ok
}
