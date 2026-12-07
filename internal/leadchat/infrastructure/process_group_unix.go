//go:build !windows

package infrastructure

import "syscall"

func signalProcessGroup(pgid int, sig syscall.Signal) error {
	return syscall.Kill(-pgid, sig)
}
