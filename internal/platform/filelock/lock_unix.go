//go:build !windows

// Package filelock tranca um ficheiro entre processos.
package filelock

import (
	"os"
	"syscall"
)

// Lock espera pela posse de file; a funcao devolvida larga-a.
func Lock(file *os.File) func() {
	_ = syscall.Flock(int(file.Fd()), syscall.LOCK_EX)
	return func() { _ = syscall.Flock(int(file.Fd()), syscall.LOCK_UN) }
}
