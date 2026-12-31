package history

import (
	"database/sql"
	"encoding/json"
	"sync"
	"time"

	"bindnet/backend/internal/trace"
)

// saveEach: de quanto em quanto tempo se grava so a hora de uma sessao em uso. E
// o que se perde, no pior caso, se o servidor cair.
const saveEach = 15 * time.Second

type slot struct{ pairing, kind, direction string }

// Ledger junta o que o agente conta em sessoes. Observe so mexe em memoria; quem
// grava e o ciclo (Run), a parte.
type Ledger struct {
	db *sql.DB

	// writing deixa uma so gravacao de cada vez.
	writing sync.Mutex

	mu     sync.Mutex
	loaded bool
	open   map[slot]*Session
	// ended sao as sessoes cujo acordo acabou, ate o agente deixar de as contar.
	ended map[slot]bool
	// waiting e o que falta gravar, pela ultima versao de cada sessao.
	waiting map[string]Session
}

func New(db *sql.DB) *Ledger {
	return &Ledger{db: db, open: map[slot]*Session{}, ended: map[slot]bool{}, waiting: map[string]Session{}}
}

// Observe recebe cada estado do agente.
func (l *Ledger) Observe(status json.RawMessage, now time.Time) {
	activities, ok := Read(status)
	if !ok {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	seen := map[slot]bool{}
	for _, a := range activities {
		at := slot{a.Pairing, a.Kind, a.Direction}
		seen[at] = true
		if l.ended[at] {
			continue
		}
		current := l.open[at]
		if current != nil && now.Sub(current.LastSeen) > Grace {
			l.finish(at, current)
			current = nil
		}
		if current == nil {
			l.open[at] = newSession(a, now)
			l.save(l.open[at], now)
			trace.Report(trace.Event{Channel: at.kind, Action: "session_started", Direction: at.direction, Result: "ok",
				PairingID: at.pairing, Medium: a.Medium, Details: map[string]any{"uses": a.Uses}})
		} else if current.use(a, now) || now.Sub(current.saved) >= saveEach {
			l.save(current, now)
		}
	}
	for at, current := range l.open {
		if !seen[at] && !current.idle {
			current.pause(now)
			l.save(current, now)
		}
	}
	for at := range l.ended {
		if !seen[at] {
			delete(l.ended, at)
		}
	}
}

func (l *Ledger) save(s *Session, now time.Time) {
	s.saved = now
	l.waiting[s.ID] = s.copied()
}

func (l *Ledger) finish(at slot, s *Session) {
	s.finish()
	delete(l.open, at)
	l.waiting[s.ID] = s.copied()
	trace.Report(trace.Event{Channel: at.kind, Action: "session_ended", Direction: at.direction, Result: "ok",
		PairingID: at.pairing, Details: map[string]any{"seconds": int64(s.EndedAt.Sub(s.StartedAt).Seconds()), "approximate": s.Approximate}})
}

// End fecha as sessoes de um acordo que acabou: nao ha pausa a esperar.
func (l *Ledger) End(pairing, kind string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for at, current := range l.open {
		if at.pairing == pairing && at.kind == kind {
			current.pause(now)
			l.finish(at, current)
			l.ended[at] = true
		}
	}
}

// Renew: ha um acordo novo, e o que se fizer com ele volta a contar.
func (l *Ledger) Renew(pairing, kind string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for at := range l.ended {
		if at.pairing == pairing && at.kind == kind {
			delete(l.ended, at)
		}
	}
}

// Keep fecha as sessoes de um tipo cujo acordo ja nao vale (prazo, no removido).
func (l *Ledger) Keep(kind string, valid map[string]bool, now time.Time) {
	l.mu.Lock()
	gone := map[string]bool{}
	for at := range l.open {
		if at.kind == kind && !valid[at.pairing] {
			gone[at.pairing] = true
		}
	}
	l.mu.Unlock()
	for pairing := range gone {
		l.End(pairing, kind, now)
	}
}

// expire fecha as que pararam ha mais de Grace.
func (l *Ledger) expire(now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for at, current := range l.open {
		if now.Sub(current.LastSeen) > Grace {
			l.finish(at, current)
		}
	}
}
