// INPUT: 子进程。
// OUTPUT: configureProcess 的 Windows 实现（隐藏控制台窗口并以 taskkill 整树结束）。
// POS: Windows 平台的进程设置。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package tasks

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

func configureProcess(cmd *exec.Cmd) {
	hideWindow(cmd)
	cmd.Cancel = func() error {
		killer := filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe")
		killCmd := exec.Command(killer, "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		hideWindow(killCmd)
		if err := killCmd.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
