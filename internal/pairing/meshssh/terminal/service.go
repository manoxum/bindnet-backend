// Package terminal e o terminal do painel: um cliente do SSH da malha que corre
// no backend e fala com o browser por WebSocket. Usa a mesma ligacao assinada, a
// mesma aprovacao do dono e a mesma conta dedicada de um "ssh" normal; nao abre
// nenhum caminho novo para o computador. O que se escreve nunca e registado.
package terminal

import (
	"context"
	"database/sql"
	"io"
	"time"

	"golang.org/x/crypto/ssh"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/pairing/meshssh/terminal/entry"
	"bindnet/backend/internal/pairing/model"
)

const (
	idleLimit   = 30 * time.Minute
	idleWarning = time.Minute
)

// Link e o SSH da malha visto por este pacote.
type Link struct {
	DB *sql.DB
	// Dial abre o tunel ate ao gateway do outro no; espera pela aprovacao.
	Dial func(ctx context.Context, p model.Pairing) (io.ReadWriteCloser, ssh.PublicKey, error)
	// CanReceive: o modo da malha deixa usar o que os outros oferecem.
	CanReceive func(ctx context.Context) bool
	// Reason traduz a recusa do outro no.
	Reason func(err error) string
	// Record escreve na auditoria.
	Record func(user, event string, details map[string]any)
}

// Service guarda o que os terminais abertos partilham.
type Service struct {
	Link
	admin   *auth.Administrator
	tickets entry.Tickets
	slots   entry.Slots
	idle    time.Duration
	warning time.Duration
}

func New(admin *auth.Administrator, link Link) *Service {
	return &Service{Link: link, admin: admin, idle: idleLimit, warning: idleWarning}
}

// record junta a area aos dados de auditoria.
func (s *Service) record(user, event string, details map[string]any) {
	details["section"] = "mesh-ssh"
	s.Record(user, event, details)
}
