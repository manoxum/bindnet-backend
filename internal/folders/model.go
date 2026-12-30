// Package folders guarda as pastas partilhadas entre nos emparelhados: quem
// partilha o que, com quem, ate quando e para ler ou tambem escrever. Os
// ficheiros nunca passam por aqui em claro, nem o caminho deles no disco: quem
// os le e escreve sao os programas de computador dos dois lados, que falam por
// uma ligacao cifrada entre eles (docs/SoT/folders.md).
package folders

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"

	"bindnet/backend/internal/pairing"
)

// Sentidos, vistos deste no.
const (
	Out = "out" // a pasta e deste computador
	In  = "in"  // a pasta e do outro
)

// Estados de uma partilha.
const (
	StatePendingOut = "pending_out"
	StatePendingIn  = "pending_in"
	StateActive     = "active"
	StateDeclined   = "declined"
	StateEnded      = "ended"
)

const (
	maxMinutes = 366 * 24 * 60
	maxName    = 80
	// maxOpen limita as partilhas vivas com um no: o outro lado tambem as cria.
	maxOpen = 50
	// maxKept inclui as que acabaram: oferecer e retirar nao enche a base.
	maxKept = 300
	// keepEnded: quanto tempo se mostra uma partilha que acabou.
	keepEnded = 7 * 24 * time.Hour
)

var idPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

// Folder e uma pasta partilhada com um no.
type Folder struct {
	ID        string `json:"id"`
	PairingID string `json:"pairingId"`
	Node      string `json:"node"`
	Direction string `json:"direction"`
	Name      string `json:"name"`
	Write     bool   `json:"write"`
	// Gateway: o dono deixa esta pasta passar tambem pelo gateway (Pangolin). Sem
	// isto so vai pela rede local, cabo ou internet direta.
	Gateway bool `json:"gateway"`
	// Removable: e uma pen ou um disco USB; o programa de quem a recebe monta-a sozinho.
	Removable bool `json:"removable,omitempty"`
	// Minutes conta a partir da aceitacao (0 = enquanto durar o emparelhamento).
	Minutes   int        `json:"minutes"`
	State     string     `json:"state"`
	ExpiresAt *time.Time `json:"expiresAt,omitempty"`
	// Linked: a pasta do outro aparece neste computador.
	Linked bool `json:"linked"`
	// Notice: o outro no ainda nao soube que acabou.
	Notice    bool      `json:"-"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func (f Folder) open() bool {
	return f.State == StatePendingIn || f.State == StatePendingOut || f.State == StateActive
}

func (f Folder) validate() error {
	switch {
	case !idPattern.MatchString(f.ID):
		return errors.New("partilha inválida")
	case f.Name == "" || len(f.Name) > maxName*4 || len([]rune(f.Name)) > maxName || strings.ContainsFunc(f.Name, unicode.IsControl):
		return errors.New("o nome da pasta tem de ter entre 1 e 80 letras")
	case f.Minutes < 0 || f.Minutes > maxMinutes:
		return errors.New("validade inválida")
	}
	return nil
}

// activate comeca a contar o prazo.
func (f *Folder) activate(now time.Time) {
	f.State, f.ExpiresAt, f.Notice = StateActive, nil, false
	if f.Minutes > 0 {
		at := now.Add(time.Duration(f.Minutes) * time.Minute)
		f.ExpiresAt = &at
	}
}

// seen junta o que o emparelhamento decide: o nome do no e o prazo dele.
func (f Folder) seen(p pairing.Pairing, now time.Time) Folder {
	f.Node = p.PeerName
	if until := p.EffectiveExpiry(); f.State == StateActive && until != nil && (f.ExpiresAt == nil || until.Before(*f.ExpiresAt)) {
		f.ExpiresAt = until
	}
	if f.State == StateActive && (!p.Live(now) || f.ExpiresAt != nil && !now.Before(*f.ExpiresAt)) {
		f.State, f.Linked = StateEnded, false
	}
	return f
}

// keyOf e a chave com que os dois programas se reconhecem nesta partilha. Cada
// uma tem a sua: acabar com ela nao deixa nada que sirva noutra.
func keyOf(sharedKey, id string) string {
	mac := hmac.New(sha256.New, []byte(sharedKey))
	mac.Write([]byte("bindnet-folder-v1:" + id))
	return hex.EncodeToString(mac.Sum(nil))
}

// errNoDirect: a pasta nao passa pelo gateway e nao ha outro caminho agora.
var errNoDirect = refusal{502, "não há caminho direto para o outro computador; o dono da pasta pode deixá-la passar pelo gateway"}

// errPeerDown: a pasta ja passa pelo gateway e nenhum caminho respondeu - o outro
// no esta mesmo inalcancavel (desligado, a reiniciar, ou sem internet), nao e so
// uma recusa dele. Sem isto o 400 saia com o erro cru da ligacao (ex.: "EOF").
var errPeerDown = refusal{503, "o outro computador está desligado, a reiniciar ou sem internet; tente de novo daqui a pouco"}

var tooMany = refusal{http.StatusTooManyRequests, "demasiadas ligações a esta pasta"}

// Dependem do caminho por onde o pedido veio: por outro ainda pode valer. O 421
// diz isso mesmo; um 403 e de vez, e o app nao tentaria o caminho seguinte.
var (
	errByGateway = refusal{http.StatusMisdirectedRequest, "esta pasta não passa pelo gateway"}
	errByMedium  = refusal{http.StatusMisdirectedRequest, "este computador não aceita serviços por este meio"}
)
