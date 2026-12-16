//go:build !linux

package connect

import "syscall"

func sysProcAttr() *syscall.SysProcAttr { return nil }
