// Package terminalide 把编辑器的实时选区共享给本机终端里的 AI 代理（Claude Code、Codex、Antigravity CLI），并让终端的 shell 在启动文件加载完后进入项目的 Go / Python 环境。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - agy.go：ConfigureAgyHook：登记 Revtrail 钩子；Server.agySelection：每轮提问第一次调用模型前注入选区。
//   - agy_test.go：真实 sh 与 curl 执行已登记的 agy 钩子，只在每轮第一次调用时注入选区。
//   - codex.go：Server.codexSelection：返回当前选区；Server.selectionContext：给钩子注入的选区说明。
//   - hook.go：ConfigureCodexHook：登记 Revtrail 钩子；hooks.json 的读写。
//   - launcher.go：Server.Launch：带 IDE 凭据启动终端 shell 与代理。
//   - server.go：Server：本机服务，向 Claude Code / Codex / Antigravity CLI 提供选区。
//   - shellinit.go：WithInit：zsh / bash 在用户启动文件之后执行初始化脚本，其它程序启动时拿到变量；Quote。
//   - server_test.go：WebSocket 并发写与 Close 幂等测试。
//   - shellinit_test.go：真实 zsh / bash 下初始化脚本在 .zshrc 之后生效的测试。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package terminalide
