package remotecontrol

// «Encerrar tudo»: acaba com todas as sessoes nos dois sentidos e com tudo o que
// deixaria alguem voltar sozinho. So precisa deste lado: a chave de cada acordo
// morre aqui, e o aviso ao outro no repete-se ate chegar (End).

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/auth"
)

// EndedAll e o que se encerrou.
type EndedAll struct {
	Sessions int `json:"sessions"`
	Requests int `json:"requests"`
	// Passwords: nos que deixaram de ter senha para controlar este computador.
	Passwords int      `json:"passwords"`
	Nodes     []string `json:"nodes"`
}

// EndAll encerra os acordos de controle e de ecra externo, cancela os pedidos e
// desliga as senhas dos nos e a camara e o micro dos celulares (com uma, o outro voltava a entrar sem ninguem aceitar).
// Uma falha num no nao poupa os outros.
func (s *Service) EndAll(ctx context.Context) (EndedAll, error) {
	out := EndedAll{Nodes: []string{}}
	// Os dois: um pedido com senha a meio, de qualquer tipo, tem de dar por ela apagada.
	s.saving.Lock()
	s.display.saving.Lock()
	result, failure := s.db.ExecContext(ctx, `DELETE FROM mesh_remote_password`)
	s.display.saving.Unlock()
	s.saving.Unlock()
	if failure == nil {
		count, _ := result.RowsAffected()
		out.Passwords = int(count)
	}
	// Um pedido com senha ja conferido pode ainda estar a gravar: ve-se de novo.
	for range 3 {
		left, err := s.endOpen(ctx, &out)
		if left == 0 {
			failure = errors.Join(failure, err)
			break
		}
	}
	s.sessions.Clear()
	devices, err := s.devices.EndAll(ctx)
	out.Sessions += devices
	s.wake()
	return out, errors.Join(failure, err)
}

func (s *Service) endOpen(ctx context.Context, out *EndedAll) (int, error) {
	found, failure := 0, error(nil)
	for _, kind := range []*Service{s, s.display} {
		entries, err := kind.load(ctx)
		if err != nil {
			failure = errors.Join(failure, err)
			continue
		}
		for _, e := range entries {
			if !slices.Contains([]string{StatePlanned, StatePendingOut, StatePendingIn, StateCrossed, StateActive}, e.grant.State) {
				continue
			}
			if _, err := kind.End(ctx, e.pairing.ID); err != nil {
				failure = errors.Join(failure, err)
				continue
			}
			found++
			if newNode(e.pairing, e.grant, time.Now()).State == StateActive {
				out.Sessions++
			} else {
				out.Requests++
			}
			if !slices.Contains(out.Nodes, e.pairing.PeerName) {
				out.Nodes = append(out.Nodes, e.pairing.PeerName)
			}
		}
	}
	return found, failure
}

func registerEndAll(mux *http.ServeMux, admin *auth.Administrator, s *Service, aud *audit.Client) {
	mux.HandleFunc("POST /api/remote-control/end-all", auth.RequireSession(admin, func(w http.ResponseWriter, r *http.Request) {
		// Fechar a pagina a meio nao pode deixar metade por encerrar.
		ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
		defer cancel()
		ended, err := s.EndAll(ctx)
		user, _ := auth.SessionUser(r, admin)
		aud.Record(ctx, "remote_control_end_all", user, map[string]any{"section": "remote-control", "sessions": ended.Sessions,
			"requests": ended.Requests, "passwords": ended.Passwords, "complete": err == nil})
		reply(w, ended, err)
	}))
}
