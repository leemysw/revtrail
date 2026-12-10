// Package pyenv 管理 Python 环境：发现本机与项目里的 Python 解释器（virtualenv、conda、pyenv、uv、Homebrew 等）、读取版本与已装的包、新建虚拟环境，并给终端生成激活变量。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - pyenv.go：Interpreter、Inspect、Environment、Project、Discover、Packages、Base、CreateVenv、Activation。
//   - *_test.go：行为测试（1 个文件）。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package pyenv
