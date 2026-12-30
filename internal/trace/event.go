// Package trace e o rasto auditavel de tudo o que entra e sai deste no. So
// metadados: nunca conteudo, senhas, teclas nem texto copiado. So se
// acrescenta, cada linha encadeada na anterior por um hash; a unica remocao e a
// da retencao. Nada disto corre no caminho da imagem ou do controle: regista-se
// o inicio, o fim e o resultado, nunca cada gesto.
package trace

import (
	"context"
	"database/sql"
	"sync/atomic"
	"time"
)

// Sentidos, vistos deste no. Local: o que se faz no proprio no.
const (
	In    = "in"
	Out   = "out"
	Local = "local"
)

// Event e uma linha do rasto. ID vem de quem regista na origem: enviar duas
// vezes o mesmo acontecimento nao o duplica.
type Event struct {
	Seq        int64          `json:"seq"`
	ID         string         `json:"id"`
	At         time.Time      `json:"at"`
	RecordedAt time.Time      `json:"recordedAt"`
	Source     string         `json:"source"`
	Channel    string         `json:"channel"`
	Action     string         `json:"action"`
	Direction  string         `json:"direction"`
	PairingID  string         `json:"pairingId,omitempty"`
	Actor      string         `json:"actor"`
	Object     string         `json:"object"`
	Items      int            `json:"items"`
	Size       int64          `json:"sizeBytes"`
	Moved      int64          `json:"movedBytes"`
	Result     string         `json:"result"`
	Reason     string         `json:"reason"`
	IP         string         `json:"ip"`
	MAC        string         `json:"mac"`
	DeviceName string         `json:"deviceName"`
	OS         string         `json:"os"`
	AppVersion string         `json:"appVersion"`
	Medium     string         `json:"medium"`
	Details    map[string]any `json:"details"`
	// BackupRef aponta para a copia guardada do ficheiro, se houver; a copia expira, a linha fica.
	BackupRef string `json:"backupRef,omitempty"`
	PrevHash  string `json:"prevHash"`
	Hash      string `json:"hash"`
}

// sink recebe o que acontece fora de um pedido (ligacoes, avisos, acordos).
var sink atomic.Pointer[func(Event)]

// SetSink liga quem grava (no arranque, ver internal/tracecapture).
func SetSink(fn func(Event)) { sink.Store(&fn) }

// Report entrega um acontecimento sem esperar; sem ninguem ligado, nao faz nada.
func Report(e Event) {
	if fn := sink.Load(); fn != nil {
		(*fn)(e)
	}
}

// Ledger grava e le o rasto.
type Ledger struct{ db *sql.DB }

func New(db *sql.DB) *Ledger { return &Ledger{db: db} }

// Ref leva, dentro de um pedido, a referencia da copia guardada ate a linha do
// rasto (BackupRef): quem guarda nao conhece quem regista.
type Ref struct{ value atomic.Pointer[string] }

type refKey struct{}

// Value e a referencia posta durante o pedido, ou vazio.
func (r *Ref) Value() string {
	if value := r.value.Load(); value != nil {
		return *value
	}
	return ""
}

// WithRef prepara o contexto de um pedido para receber a referencia.
func WithRef(ctx context.Context) (context.Context, *Ref) {
	ref := &Ref{}
	return context.WithValue(ctx, refKey{}, ref), ref
}

// SetRef anota a referencia; sem contexto preparado nao faz nada.
func SetRef(ctx context.Context, value string) {
	if ref, ok := ctx.Value(refKey{}).(*Ref); ok {
		ref.value.Store(&value)
	}
}

// RefFrom le o que SetRef anotou.
func RefFrom(ctx context.Context) string {
	if ref, ok := ctx.Value(refKey{}).(*Ref); ok {
		return ref.Value()
	}
	return ""
}
