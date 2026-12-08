// Package languages 登记各语言的服务器：gopls、tsrs、ty、clangd、cmake-language-server 的查找（环境变量 → 托管副本 → PATH）、启动与托管安装。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - clangd.go：C / C++ 与 CMake 语言服务器的查找与启动。
//   - cmd_other.go：非 Windows 平台的子进程窗口配置空实现。
//   - cmd_windows.go：Windows 上隐藏语言服务器安装子进程控制台窗口（CREATE_NO_WINDOW）。
//   - install.go：托管 tsrs 的安装与检测。
//   - languages.go：gopls / tsrs 的查找与启动、可恢复的 Server，以及 JavaScript 文件的识别。
//   - python.go：Python 语言服务器（ty）的查找、启动与可恢复 Server。
//   - *_test.go：行为测试（2 个文件）。
//
// 新增语言时在这里加查找与启动，再在 internal/app 的语言槽位接上。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package languages
