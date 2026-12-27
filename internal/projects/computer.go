package projects

import (
	"context"
	"strings"
	"time"
	"unicode"

	"bindnet/backend/internal/projects/rules"
	"bindnet/backend/internal/projects/store"
)

// maxRunning limita o que um programa de computador pode anunciar.
const maxRunning = 50

// Running e um projeto a correr, como o programa de computador o viu.
type Running struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Kind   string `json:"kind"`
	Folder string `json:"folder"`
	Port   int    `json:"port"`
	HTTPS  bool   `json:"https"`
}

// Relay e um encaminhador aberto na ponte para uma publicacao que esta a correr.
type Relay struct {
	ID        string `json:"id"`
	Port      int    `json:"port"`
	RelayPort int    `json:"relayPort"`
	HTTPS     bool   `json:"https"`
}

type Report struct {
	Beacon  Beacon    `json:"beacon"`
	Running []Running `json:"running"`
	Relays  []Relay   `json:"relays"`
}

type computer struct {
	port    int
	seen    time.Time
	running []Running
}

// Computer recebe o que o programa de computador ve, poe a atender as
// publicacoes que ele ja encaminha e devolve o que quer publicado.
func (s *Service) Computer(ctx context.Context, report Report) (View, error) {
	s.mu.Lock()
	known := s.computers[report.Beacon.Secret]
	s.mu.Unlock()
	if known == nil || known.port != report.Beacon.Port || s.now().Sub(known.seen) > awayAfter {
		if !report.Beacon.proven(ctx, s.bridge) {
			return View{}, ErrElsewhere
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.computers[report.Beacon.Secret] = &computer{port: report.Beacon.Port, seen: s.now(), running: acceptable(report.Running)}
	published, err := store.List(ctx, s.DB)
	if err != nil {
		return View{}, err
	}
	for _, relay := range report.Relays {
		p, found := find(published, relay.ID)
		if !found || !rules.ValidPort(relay.Port) || !rules.ValidRelayPort(relay.RelayPort) {
			continue
		}
		s.alive[p.ID] = s.now()
		s.serve(ctx, p, relay)
	}
	return s.view(ctx)
}

// acceptable deixa so o que se pode publicar, com textos curtos e sem controlos.
func acceptable(running []Running) []Running {
	kept := []Running{}
	for _, r := range running {
		if len(kept) == maxRunning {
			break
		}
		if !rules.ValidKey(r.Key) || !rules.ValidPort(r.Port) {
			continue
		}
		r.Name, r.Kind, r.Folder = clean(r.Name, 80), clean(r.Kind, 40), clean(r.Folder, 200)
		kept = append(kept, r)
	}
	return kept
}

func clean(text string, limit int) string {
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || r == unicode.ReplacementChar {
			return -1
		}
		return r
	}, strings.TrimSpace(text))
	if letters := []rune(text); len(letters) > limit {
		text = string(letters[:limit])
	}
	return text
}

// present esquece os programas fechados e junta os projetos dos que restam
// (duas sessoes no mesmo computador tem um cada).
func (s *Service) present() (running []Running, here bool) {
	running = []Running{}
	seen := map[int]bool{}
	for secret, c := range s.computers {
		if s.now().Sub(c.seen) > awayAfter {
			delete(s.computers, secret)
			continue
		}
		here = true
		for _, r := range c.running {
			if !seen[r.Port] {
				seen[r.Port] = true
				running = append(running, r)
			}
		}
	}
	return running, here
}
