package remotecontrol

// As rotas das senhas de antes, para os programas que ainda nao conhecem os utilizadores remotos: sao os mesmos.

import (
	"context"
	"errors"
	"net/http"
	"time"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
	"bindnet/backend/internal/permissions"
	"bindnet/backend/internal/remotecontrol/users"
	"bindnet/backend/internal/remotecontrol/users/agreement"
)

// AccessPassword e um utilizador visto como uma senha central.
type AccessPassword struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Screen      bool     `json:"screen"`
	Nodes       []string `json:"nodes"` // de onde entra agora; nenhum se estiver suspenso
	HasPIN      bool     `json:"hasPin"`
	HasPassword bool     `json:"hasPassword"`
}

// PasswordInput cria ou altera uma senha; Password e PIN vazios mantem os atuais.
type PasswordInput struct {
	Name     string   `json:"name"`
	Password string   `json:"password"`
	PIN      string   `json:"pin"`
	Screen   bool     `json:"screen"`
	Nodes    []string `json:"nodes"`
}

func (s *Service) asPassword(ctx context.Context, u users.User) (AccessPassword, error) {
	out := AccessPassword{ID: u.ID, Name: u.Name, Screen: u.Rights.Screen, Nodes: []string{}, HasPIN: u.HasPIN, HasPassword: u.HasPassword}
	live, err := s.live(ctx)
	for node := range live {
		if u.Enters(node) {
			out.Nodes = append(out.Nodes, node)
		}
	}
	return out, err
}

// ListPasswords lista as senhas com os nos de onde cada uma entra.
func (s *Service) ListPasswords(ctx context.Context) ([]AccessPassword, error) {
	everyone, err := s.users.List(ctx)
	all := []AccessPassword{}
	for _, u := range everyone {
		one, err := s.asPassword(ctx, u)
		if err != nil {
			return all, err
		}
		all = append(all, one)
	}
	return all, err
}

// SavePassword cria (id vazio) ou altera. O que esta vista nao mostra do utilizador fica como estava.
func (s *Service) SavePassword(ctx context.Context, id string, in PasswordInput) (AccessPassword, error) {
	if id == "" && in.Password == "" && in.PIN == "" {
		return AccessPassword{}, errors.New("escreva um PIN, uma senha, ou os dois")
	}
	before, found, err := s.users.Find(ctx, id)
	if err != nil {
		return AccessPassword{}, err
	}
	live, err := s.live(ctx)
	if err != nil {
		return AccessPassword{}, err
	}
	next := before.Input()
	next.Name, next.Password, next.PIN = in.Name, in.Password, in.PIN
	if !found || next.Before {
		next.Before, next.Screen = true, in.Screen
	} else if in.Screen != before.Rights.Screen {
		next.Agreement, next.Own[agreement.Screen] = users.OwnAgreement, map[bool]string{true: permissions.On, false: permissions.Off}[in.Screen]
	}
	// Quem entra de qualquer no so passa a uma lista se lhe tirarem algum; suspenso, so volta a entrar com nos escolhidos.
	next.Enabled = !found || before.Enabled || len(in.Nodes) > 0
	if !before.AnyNode || before.Enabled && len(in.Nodes) < len(live) {
		if before.Enabled || len(in.Nodes) > 0 || !found {
			next.AnyNode, next.Nodes = false, in.Nodes
		}
	}
	saved, err := s.SaveUser(ctx, id, next)
	if err != nil {
		return AccessPassword{}, err
	}
	return s.asPassword(ctx, saved)
}

// SetPassword define a senha so de um no (vazia: tira-lhe todo o acesso que nao seja de qualquer no).
func (s *Service) SetPassword(ctx context.Context, id, password string, screen bool) (Node, error) {
	e, err := s.find(ctx, id)
	if err != nil {
		return Node{}, err
	}
	err = s.changing(ctx, func() error {
		if password == "" {
			return s.users.Unlink(ctx, id)
		}
		if !e.pairing.Live(time.Now()) {
			return users.ErrNotTrusted
		}
		return s.users.SetOnly(ctx, id, e.pairing.PeerName, password, screen)
	})
	if err != nil {
		return Node{}, err
	}
	node := newNode(e.pairing, e.grant, time.Now())
	node.Password, node.PasswordScreen = password != "", password != "" && screen
	return node, nil
}

// registerVault sao as rotas das senhas centrais (so com sessao).
func registerVault(mux *http.ServeMux, admin *auth.Administrator, s *Service, aud *audit.Client) {
	record := func(r *http.Request, event, id string) {
		user, _ := auth.SessionUser(r, admin)
		aud.Record(r.Context(), event, user, map[string]any{"section": "remote-control", "password": id})
	}
	mux.HandleFunc("GET /api/remote-control/passwords", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		all, err := s.ListPasswords(r.Context())
		reply(w, all, err)
	}))
	save := auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		var input PasswordInput
		if !decode(w, r, &input) {
			return
		}
		saved, err := s.SavePassword(r.Context(), r.PathValue("id"), input)
		if err == nil {
			record(r, "remote_control_password_saved", saved.ID)
		}
		reply(w, saved, err)
	})
	mux.HandleFunc("POST /api/remote-control/passwords", save)
	mux.HandleFunc("PUT /api/remote-control/passwords/{id}", save)
	mux.HandleFunc("DELETE /api/remote-control/passwords/{id}", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		err := s.DeleteUser(r.Context(), id)
		if err == nil {
			record(r, "remote_control_password_deleted", id)
		}
		reply(w, map[string]bool{"ok": true}, err)
	}))
}
