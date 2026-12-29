package trace

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"
	"unicode"
)

const (
	maxText    = 300
	maxDetails = 4096
)

var (
	word = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)
	uuid = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	// secret apanha chaves que podiam trazer conteudo ou segredos.
	secret = regexp.MustCompile(`(?i)pass|senha|secret|token|cookie|pin$|^pin|key|content|text|clip|authorization`)
)

// clean normaliza o que vem de fora. O que nao se reconhece e recusado; o que
// pode levar um segredo nao se guarda.
func clean(e Event, now time.Time) (Event, error) {
	for name, value := range map[string]string{"source": e.Source, "channel": e.Channel, "action": e.Action, "result": e.Result} {
		if !word.MatchString(value) {
			return e, fmt.Errorf("campo %s invalido", name)
		}
	}
	if e.Direction != In && e.Direction != Out && e.Direction != Local {
		return e, errors.New("sentido invalido")
	}
	if e.ID == "" {
		e.ID = newID()
	}
	e.ID, e.PairingID = strings.ToLower(e.ID), strings.ToLower(e.PairingID)
	if !uuid.MatchString(e.ID) || e.PairingID != "" && !uuid.MatchString(e.PairingID) {
		return e, errors.New("identificador invalido")
	}
	if e.At.IsZero() {
		e.At = now
	}
	// A precisao do Postgres: senao o hash lido nao batia com o gravado.
	e.At, e.RecordedAt = e.At.UTC().Truncate(time.Microsecond), now.UTC().Truncate(time.Microsecond)
	for _, field := range []*string{&e.Actor, &e.Object, &e.Reason, &e.DeviceName, &e.OS, &e.AppVersion, &e.Medium} {
		*field = text(*field)
	}
	if ip := net.ParseIP(e.IP); ip != nil {
		e.IP = ip.String()
	} else {
		e.IP = ""
	}
	if mac, err := net.ParseMAC(e.MAC); err == nil {
		e.MAC = mac.String()
	} else {
		e.MAC = ""
	}
	e.Items, e.Size, e.Moved = max(e.Items, 0), max(e.Size, 0), max(e.Moved, 0)
	e.Details = details(e.Details)
	e.BackupRef = text(e.BackupRef)
	// Na area de transferencia o «nome» seria o proprio texto copiado.
	if e.Channel == "clipboard" {
		e.Object = ""
	}
	return e, nil
}

// text tira caracteres de controle e corta sem partir letras.
func text(value string) string {
	kept := []rune(strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(value, "")))
	return string(kept[:min(len(kept), maxText)])
}

// details guarda so valores simples, sem chaves que soem a segredo ou conteudo.
func details(found map[string]any) map[string]any {
	kept := map[string]any{}
	for key, value := range found {
		if secret.MatchString(key) {
			continue
		}
		switch v := value.(type) {
		case string:
			kept[text(key)] = text(v)
		case bool, int, int64, float64:
			kept[text(key)] = v
		}
	}
	if raw, err := json.Marshal(kept); err != nil || len(raw) > maxDetails {
		return map[string]any{"truncated": true}
	}
	return kept
}

func newID() string {
	raw := make([]byte, 16)
	_, _ = rand.Read(raw)
	raw[6], raw[8] = raw[6]&0x0f|0x40, raw[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", raw[0:4], raw[4:6], raw[6:8], raw[8:10], raw[10:])
}
