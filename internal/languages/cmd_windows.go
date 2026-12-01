//go:build windows

// INPUT: 语言服务器安装子进程。
// OUTPUT: hideWindow：在 Windows 上隐藏子进程控制台窗口（CREATE_NO_WINDOW）。
// POS: Windows 平台语言服务器安装子进程配置。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package languages

import (
	"os/exec"
	"syscall"
)

const createNoWindow = 0x08000000

func hideWindow(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.HideWindow = true
	cmd.SysProcAttr.CreationFlags |= createNoWindow
}
