package connect

import "syscall"

// sysProcAttr: a program dies with the connect service that started it.
func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Pdeathsig: syscall.SIGKILL}
}
