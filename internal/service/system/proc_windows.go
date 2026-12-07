//go:build windows

package system

import "syscall"

// procAttr 让守护脚本在后台无窗口运行；breakaway 尝试脱离父进程 Job，
// 避免父进程退出时子进程被一起回收。
func procAttr(breakaway bool) *syscall.SysProcAttr {
	const (
		createNoWindow   = 0x08000000
		breakawayFromJob = 0x01000000
	)
	flags := uint32(createNoWindow)
	if breakaway {
		flags |= breakawayFromJob
	}
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
}
