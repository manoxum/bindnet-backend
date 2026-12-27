package projects

import (
	"context"
	"sort"
	"strconv"
	"strings"

	"bindnet/backend/internal/projects/rules"
	"bindnet/backend/internal/projects/store"
)

// Estados de uma publicacao.
const (
	StateOpening = "opening" // a espera do encaminhador ou do nginx
	StateActive  = "active"
	StateStopped = "stopped" // o projeto (ou o programa de computador) esta fechado
	StateFailed  = "failed"
)

// Published e uma publicacao como o painel e o programa de computador a mostram.
type Published struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Domain    string `json:"domain"`
	URL       string `json:"url"`
	Key       string `json:"key"`
	Kind      string `json:"kind"`
	Folder    string `json:"folder"`
	Port      int    `json:"port"`
	RelayPort int    `json:"relayPort"`
	Pinned    bool   `json:"pinned"`
	State     string `json:"state"`
	Error     string `json:"error,omitempty"`
}

// Candidate e um projeto a correr por publicar, com um nome livre para ele.
type Candidate struct {
	Running
	Suggested string `json:"suggested"`
}

type View struct {
	Bridge string `json:"bridge"`
	Zone   string `json:"zone"`
	// Computer: ha um programa de computador aberto nesta maquina.
	Computer  bool        `json:"computer"`
	Running   []Candidate `json:"running"`
	Published []Published `json:"published"`
}

func (s *Service) View(ctx context.Context) (View, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.view(ctx)
}

func (s *Service) view(ctx context.Context) (View, error) {
	zone, err := s.Zone(ctx)
	if err != nil {
		return View{}, err
	}
	stored, err := store.List(ctx, s.DB)
	if err != nil {
		return View{}, err
	}
	running, here := s.present()
	view := View{Bridge: s.bridge, Zone: zone, Computer: here, Running: []Candidate{}, Published: []Published{}}
	taken := map[string]bool{}
	for _, p := range stored {
		taken[p.Name] = true
		alive := here && s.now().Sub(s.alive[p.ID]) < awayAfter
		view.Published = append(view.Published, s.published(p, alive))
	}
	used, err := s.inUse()
	if err != nil {
		return View{}, err
	}
	for _, r := range running {
		if !publishedAs(stored, r) {
			free := func(name string) bool { return !taken[name] && !used[name+"."+zone] }
			view.Running = append(view.Running, Candidate{Running: r, Suggested: suggest(r.Name, free)})
		}
	}
	sort.Slice(view.Running, func(i, j int) bool { return view.Running[i].Port < view.Running[j].Port })
	return view, nil
}

func (s *Service) published(p store.Project, alive bool) Published {
	state := StateActive
	switch {
	case !alive:
		state = StateStopped
	case p.LastError != "":
		state = StateFailed
	case p.RelayPort == 0:
		state = StateOpening
	}
	return Published{ID: p.ID, Name: p.Name, Domain: p.Domain, URL: "https://" + p.Domain, Key: p.Key, Kind: p.Kind,
		Folder: p.Folder, Port: p.Port, RelayPort: p.RelayPort, Pinned: p.Pinned, State: state, Error: p.LastError}
}

func publishedAs(stored []store.Project, r Running) bool {
	for _, p := range stored {
		if p.Key == r.Key && p.Port == r.Port {
			return true
		}
	}
	return false
}

// suggest da um nome livre: loja, loja-dev (o costume quando a versao instalada
// ja usa o nome), loja-dev-2...
func suggest(name string, free func(string) bool) string {
	base := strings.TrimRight(name[:min(len(name), 32)], "-")
	if !rules.ValidName(base + "-dev") {
		name, base = "projeto", "projeto"
	}
	for i := range 20 {
		candidate := name
		if i > 0 {
			candidate = base + "-dev"
		}
		if i > 1 {
			candidate += "-" + strconv.Itoa(i)
		}
		if rules.ValidName(candidate) && free(candidate) {
			return candidate
		}
	}
	return ""
}
