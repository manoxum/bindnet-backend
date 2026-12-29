package trace

import (
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// parse le os filtros do endereco; um valor mal escrito e recusado, para o
// painel nunca mostrar tudo quando se pediu uma parte.
func parse(q url.Values) (Filter, error) {
	f := Filter{PairingID: strings.ToLower(q.Get("pairing")), Direction: q.Get("direction"), Channel: q.Get("channel"), Limit: defaultLimit}
	bad := errors.New("filtro invalido")
	if f.PairingID != "" && !uuid.MatchString(f.PairingID) || f.Channel != "" && !word.MatchString(f.Channel) {
		return f, bad
	}
	if d := f.Direction; d != "" && d != In && d != Out && d != Local {
		return f, bad
	}
	var err error
	for name, target := range map[string]*time.Time{"from": &f.From, "to": &f.To} {
		if value := q.Get(name); value != "" {
			if *target, err = time.Parse(time.RFC3339, value); err != nil {
				return f, bad
			}
		}
	}
	if value := q.Get("before"); value != "" {
		if f.Before, err = strconv.ParseInt(value, 10, 64); err != nil || f.Before < 1 {
			return f, bad
		}
	}
	if value := q.Get("limit"); value != "" {
		if f.Limit, err = strconv.Atoi(value); err != nil || f.Limit < 1 || f.Limit > maxLimit {
			return f, bad
		}
	}
	return f, nil
}
