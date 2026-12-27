package meshssh

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"golang.org/x/crypto/ssh"

	"bindnet/backend/internal/pairing/meshssh/hostkeys"
	"bindnet/backend/internal/pairing/meshssh/records"
	"bindnet/backend/internal/pairing/model"
)

// awaitApproval avisa o dono e espera a decisao; responde ao pedido e devolve
// false se foi negado, expirou ou o outro desistiu.
func (s *SSH) awaitApproval(w http.ResponseWriter, r *http.Request, p model.Pairing, cfg records.SSHPeer, requestID int64, decision <-chan bool) bool {
	ctx := r.Context()
	s.Emit("🔐 Pedido de acesso SSH", fmt.Sprintf("%s quer abrir uma sessão SSH neste computador como %s. Aprove ou negue em Bindnets › %s (60 s).", p.PeerName, cfg.HostUser, p.PeerName), true)
	select {
	case approved := <-decision:
		if !approved {
			records.SetRequest(ctx, s.DB, requestID, "denied", "painel")
			http.Error(w, "acesso negado pelo dono", http.StatusForbidden)
			return false
		}
	case <-time.After(sshApprovalWait):
		records.SetRequest(ctx, s.DB, requestID, "expired", "")
		s.Emit("⌛ Pedido SSH expirou", fmt.Sprintf("Ninguém respondeu ao pedido de %s a tempo.", p.PeerName), false)
		http.Error(w, "sem resposta do dono a tempo", http.StatusRequestTimeout)
		return false
	case <-ctx.Done():
		records.SetRequest(ctx, s.DB, requestID, "expired", "")
		return false
	}
	return true
}

// hostKey confere o sshd deste computador e avisa o dono se a chave mudou: so
// ele sabe se foi uma reinstalacao ou outra maquina no lugar da sua.
func (s *SSH) hostKey(ctx context.Context, p model.Pairing, target string) ssh.HostKeyCallback {
	verify := hostkeys.Host(ctx, s.DB, p.ID, target)
	return func(name string, address net.Addr, key ssh.PublicKey) error {
		err := verify(name, address, key)
		var changed *hostkeys.Changed
		if errors.As(err, &changed) {
			s.Emit("🔐 SSH recusado: a chave deste computador mudou", fmt.Sprintf("O sshd em %s apresentou outra chave. Se o reinstalou, esqueça a chave antiga em Bindnets › %s › SSH.", target, p.PeerName), true)
		}
		return err
	}
}
