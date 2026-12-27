// Package push leva os eventos do sino aos browsers inscritos, mesmo com o
// painel fechado (Web Push). Quem publica o evento nunca espera: entra numa
// fila com limite e o resto corre a parte.
package push

import (
	"context"
	"database/sql"
	"log"
	"sync/atomic"
	"time"

	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/notify"
	"bindnet/backend/internal/notify/push/webpush"
)

const (
	eventQueue = 64
	// maxPending: entregas em curso ou a espera de repeticao.
	maxPending = 200
	senders    = 3
)

// retries: esperas entre tentativas, se o servico de push falhar.
var retries = []time.Duration{30 * time.Second, 5 * time.Minute, 30 * time.Minute}

type delivery struct {
	subscription int64
	body         []byte
	expires      time.Time
	urgent       bool
	attempt      int
}

type Service struct {
	db      *sql.DB
	admin   *auth.Administrator
	client  *webpush.Client
	retries []time.Duration
	events  chan notify.Item
	jobs    chan delivery
	pending atomic.Int32
}

// NewService prepara a chave VAPID. contact e o que o servico de push ve de
// quem envia: um endereco generico, nunca o do dono.
func NewService(ctx context.Context, db *sql.DB, admin *auth.Administrator, contact string) (*Service, error) {
	key, err := loadKey(ctx, db)
	if err != nil {
		return nil, err
	}
	return newService(db, admin, webpush.NewClient(key, contact)), nil
}

func newService(db *sql.DB, admin *auth.Administrator, client *webpush.Client) *Service {
	s := &Service{db: db, admin: admin, client: client, retries: retries, events: make(chan notify.Item, eventQueue), jobs: make(chan delivery, maxPending)}
	admin.OnSessionEnd(s.endSession)
	return s
}

// Enqueue nunca bloqueia: com a fila cheia o aviso fica so no sino.
func (s *Service) Enqueue(item notify.Item) {
	select {
	case s.events <- item:
	default:
		log.Printf("[backend] push: fila cheia; o aviso %d ficou so no sino", item.ID)
	}
}

// Run distribui os eventos pelas inscricoes ate ctx acabar.
func (s *Service) Run(ctx context.Context) {
	for range senders {
		go s.sendLoop(ctx)
	}
	clean := time.NewTicker(time.Hour)
	defer clean.Stop()
	s.clean(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-clean.C:
			s.clean(ctx)
		case item := <-s.events:
			s.fanOut(ctx, item)
		}
	}
}

func (s *Service) fanOut(ctx context.Context, item notify.Item) {
	rows, err := list(ctx, s.db)
	if err != nil {
		log.Printf("[backend] push: falha ao ler as inscricoes: %v", err)
		return
	}
	msg, ttl := describe(item)
	for _, r := range rows {
		if !r.wants(item.Kind) {
			continue
		}
		s.queue(delivery{subscription: r.id, body: msg.encode(), expires: item.CreatedAt.Add(ttl), urgent: ttl <= askFor})
	}
}

func (s *Service) queue(d delivery) {
	if s.pending.Add(1) > maxPending {
		s.pending.Add(-1)
		log.Printf("[backend] push: demasiados avisos por entregar; um foi descartado")
		return
	}
	s.jobs <- d // cabe sempre: pending nunca passa da capacidade
}

func (r row) wants(kind string) bool {
	for _, k := range r.kinds {
		if k == kind {
			return true
		}
	}
	return false
}
