//go:build !windows

// INPUT: 语言服务器安装子进程。
// OUTPUT: hideWindow：非 Windows 平台的空实现。
// POS: 非 Windows 平台语言服务器安装子进程配置。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package languages

import "os/exec"

func hideWindow(*exec.Cmd) {}
