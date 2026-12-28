//go:build !windows

package hostdir

import (
	"os"
	"syscall"
)

// ownLikeRoot da ao que o backend (root) cria o dono da pasta do host, para o
// utilizador da maquina poder mexer nos ficheiros sem sudo.
func (h HostDir) ownLikeRoot(path string) {
	info, err := os.Stat(h.Root)
	if err != nil {
		return
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		_ = os.Lchown(path, int(st.Uid), int(st.Gid))
	}
}
