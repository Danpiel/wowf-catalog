//go:build !(linux || darwin || freebsd || netbsd || openbsd)

package server

import "syscall"

// (no SO_REUSEPORT here: a second copy can't share the port, which only the launcher on Linux needs)
func reusePort(network, address string, c syscall.RawConn) error { return nil }
