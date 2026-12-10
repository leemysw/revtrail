// Package goenv 管理 Go 环境：发现本机的 Go SDK、读取版本，并按设置里选的 GOROOT、GOPATH 与环境变量生成子进程的环境和 go 命令。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - goenv.go：SDK、Inspect、Discover、System、Settings.Environ / Terminal / Go。
//   - *_test.go：行为测试（1 个文件）。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package goenv
