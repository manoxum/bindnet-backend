package meshssh

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/netaddr"
	"bindnet/backend/internal/pairing/protocol"
)

// dialSSHPeer abre o tunel ate ao gateway SSH do outro no (canais por ordem).
func (s *SSH) dialSSHPeer(ctx context.Context, p model.Pairing) (io.ReadWriteCloser, error) {
	if !p.Live(time.Now()) {
		return nil, errors.New("emparelhamento inativo")
	}
	if !s.MeshMode(ctx).CanReceive() {
		return nil, errors.New("este Bindnet não está a receber serviços (modo da malha)")
	}
	var failures []string
	for _, channel := range netaddr.Ordered(p) {
		stream, err := dialSSHChannel(ctx, channel, s.PanelPort, p)
		if err == nil {
			return stream, nil
		}
		failures = append(failures, channel+": "+err.Error())
		var refused *protocol.PeerError
		if errors.As(err, &refused) && (refused.Status == http.StatusForbidden || refused.Status == http.StatusRequestTimeout) {
			return nil, err // o dono recusou: nao adianta outro canal
		}
	}
	return nil, errors.New(strings.Join(failures, "; "))
}

func dialSSHChannel(ctx context.Context, channel, panelPort string, p model.Pairing) (io.ReadWriteCloser, error) {
	return protocol.Upgrade(ctx, channel, panelPort, p, "/ssh", sshUpgrade, sshApprovalWait+15*time.Second)
}

func sshReason(err error) string {
	var refused *protocol.PeerError
	if errors.As(err, &refused) {
		return refused.Message
	}
	return err.Error()
}
