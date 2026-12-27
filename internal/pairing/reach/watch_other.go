//go:build !linux

package reach

import "net"

// O Bindnet corre em Linux; aqui so compila.
func watch(conn net.Conn) net.Conn { return conn }
