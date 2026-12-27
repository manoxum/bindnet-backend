package meshssh

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"

	"bindnet/backend/internal/audit"
	"bindnet/backend/internal/pairing/meshssh/hostkeys"
	"bindnet/backend/internal/pairing/meshssh/terminal"
	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
)

// dialSSHPeer abre o tunel ate ao gateway SSH do outro no (canais por ordem) e
// devolve a chave que ele assinou (nil num no antigo).
func (s *SSH) dialSSHPeer(ctx context.Context, p model.Pairing) (io.ReadWriteCloser, ssh.PublicKey, error) {
	if !p.Live(time.Now()) {
		return nil, nil, errors.New("emparelhamento inativo")
	}
	if !s.MeshMode(ctx).CanReceive() {
		return nil, nil, errors.New("este Bindnet não está a receber serviços (modo da malha)")
	}
	var failures []string
	for _, channel := range netaddr.Ordered(p) {
		stream, key, err := dialSSHChannel(ctx, channel, s.PanelPort, p)
		if err == nil {
			return stream, key, nil
		}
		failures = append(failures, channel+": "+err.Error())
		var refused *protocol.PeerError
		if errors.As(err, &refused) && (refused.Status == http.StatusForbidden || refused.Status == http.StatusRequestTimeout) {
			return nil, nil, err // o dono recusou: nao adianta outro canal
		}
	}
	return nil, nil, errors.New(strings.Join(failures, "; "))
}

func dialSSHChannel(ctx context.Context, channel, panelPort string, p model.Pairing) (io.ReadWriteCloser, ssh.PublicKey, error) {
	stream, response, err := protocol.UpgradeResponse(ctx, channel, panelPort, p, "/ssh", sshUpgrade, sshApprovalWait+15*time.Second)
	if err != nil {
		return nil, nil, err
	}
	key, err := hostkeys.Announced(response, p)
	if err != nil {
		_ = stream.Close()
		return nil, nil, err
	}
	return stream, key, nil
}

// terminalLink da ao terminal do painel o mesmo caminho das portas locais.
func (s *SSH) terminalLink(aud *audit.Client) terminal.Link {
	link := terminal.Link{
		Dial:       s.dialSSHPeer,
		CanReceive: func(ctx context.Context) bool { return s.MeshMode(ctx).CanReceive() },
		Reason:     sshReason,
		Record: func(user, event string, details map[string]any) {
			aud.Record(context.Background(), event, user, details)
		},
	}
	if s != nil { // nil so no teste que confere os caminhos registados
		link.DB = s.DB
	}
	return link
}

func sshReason(err error) string {
	var refused *protocol.PeerError
	if errors.As(err, &refused) {
		return refused.Message
	}
	return err.Error()
}
