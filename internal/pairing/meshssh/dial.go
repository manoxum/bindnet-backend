package meshssh

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"bindnet/backend/internal/pairing/model"
	"bindnet/backend/internal/pairing/protocol"
	"bindnet/backend/internal/pairing/sealed"
	"bindnet/backend/internal/pairing/ways"
)

// dialSSHPeer abre o tunel ate ao gateway SSH do outro no (caminhos por ordem, sempre
// por dentro do TLS dos dois nos).
func (s *SSH) dialSSHPeer(ctx context.Context, p model.Pairing) (io.ReadWriteCloser, error) {
	if !p.Live(time.Now()) {
		return nil, errors.New("emparelhamento inativo")
	}
	if !s.MeshMode(ctx).CanReceive() {
		return nil, errors.New("este Bindnet não está a receber serviços (modo da malha)")
	}
	var failures []string
	for path := range s.Ways.Paths(ctx, p, nil) {
		stream, err := dialSSHPath(ctx, path, p)
		if err == nil {
			return stream, nil
		}
		failures = append(failures, path.Medium+": "+err.Error())
		var refused *protocol.PeerError
		if errors.As(err, &refused) && (refused.Status == http.StatusForbidden || refused.Status == http.StatusRequestTimeout) {
			return nil, err // o dono recusou: nao adianta outro caminho
		}
	}
	if len(failures) == 0 {
		return nil, sealed.ErrNoCA
	}
	return nil, errors.New(strings.Join(failures, "; "))
}

func dialSSHPath(ctx context.Context, path ways.Path, p model.Pairing) (io.ReadWriteCloser, error) {
	conn, err := path.Dial(ctx)
	if err != nil {
		path.Missed()
		return nil, err
	}
	return protocol.UpgradeOver(ctx, conn, p, "/ssh", sshUpgrade, sshApprovalWait+15*time.Second)
}

func sshReason(err error) string {
	var refused *protocol.PeerError
	if errors.As(err, &refused) {
		return refused.Message
	}
	return err.Error()
}
