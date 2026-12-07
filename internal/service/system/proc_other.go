//go:build !windows

package system

import "syscall"

func procAttr(_ bool) *syscall.SysProcAttr {
	return nil
}
