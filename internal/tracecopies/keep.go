package tracecopies

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"log"
	"sync"
	"sync/atomic"
	"time"

	"bindnet/backend/internal/blobstore"
	"bindnet/backend/internal/trace"
)

const bucket = "bindnet-trace"

// Service tem as escolhas em memoria: desligada, um envio so paga essa leitura.
type Service struct {
	db       *sql.DB
	blobs    *blobstore.Store
	settings atomic.Pointer[Settings]
	// mu junta o nome novo em disco e a entrada na fila, para a limpeza nunca
	// tomar por orfao um ficheiro cuja linha ainda vai ser gravada.
	mu    sync.Mutex
	queue chan Copy
}

func New(db *sql.DB, blobs *blobstore.Store) *Service {
	s := &Service{db: db, blobs: blobs, queue: make(chan Copy, 256)}
	s.use(Defaults())
	return s
}

func (s *Service) use(v Settings)    { s.settings.Store(&v) }
func (s *Service) Current() Settings { return *s.settings.Load() }

// Enabled poupa a quem serve um ficheiro a consulta que so a copia precisa.
func (s *Service) Enabled() bool { return s.settings.Load().Enabled }

// Keep guarda o objeto bucket/key antes de a linha do rasto ser gravada. So cria
// um nome em disco; a base fica para Run. O mesmo objeto da a mesma referencia.
// Nunca faz falhar o envio.
func (s *Service) Keep(ctx context.Context, from, key, name string, size int64, direction string) {
	settings := s.Current()
	if !settings.wants(name, size) {
		return
	}
	ref := refOf(from, key)
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) == cap(s.queue) {
		log.Print("[backend] copia temporaria: fila cheia, ficou sem copia")
		return
	}
	if err := s.blobs.Link(from, key, bucket, ref); err != nil {
		log.Printf("[backend] copia temporaria: %v", err)
		return
	}
	s.queue <- Copy{Ref: ref, Name: name, Size: size, Direction: direction, CreatedAt: now,
		ExpiresAt: now.Add(time.Duration(settings.KeepHours) * time.Hour)}
	trace.SetRef(ctx, ref)
}

// refOf e a referencia de um objeto: a mesma enquanto ele existir.
func refOf(bucket, key string) string {
	sum := sha256.Sum256([]byte(bucket + "\x00" + key))
	return hex.EncodeToString(sum[:16])
}
