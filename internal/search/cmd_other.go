//go:build !windows

// INPUT: ripgrep 子进程。
// OUTPUT: hideWindow：非 Windows 平台的空实现。
// POS: 非 Windows 平台搜索子进程配置。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package search

import "os/exec"

func hideWindow(*exec.Cmd) {}
