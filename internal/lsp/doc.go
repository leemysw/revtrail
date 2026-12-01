// Package lsp 是 Language Server Protocol 客户端：JSON-RPC 线协议、请求与通知、协议类型，以及 UTF-8 字节列与 LSP 位置编码之间的换算。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - client.go：Client：初始化、文档同步、定义 / 实现 / 类型定义、悬浮、签名帮助、符号、诊断回调。
//   - cmd_other.go：非 Windows 平台的子进程窗口配置空实现。
//   - cmd_windows.go：Windows 上隐藏语言服务器控制台窗口（CREATE_NO_WINDOW）。
//   - refactor.go：重构请求（prepareRename / rename、codeAction 与 resolve、executeCommand、formatting）、WorkspaceEdit 解码与 workspace/applyEdit。
//   - document_symbols.go：DocumentSymbols：拍平的符号列表。
//   - jsonrpc.go：Conn：JSON-RPC 收发、调用、通知与取消。
//   - position.go：ColumnToLSP / ColumnFromLSP：UTF-8 字节列与 UTF-16 / 32 列互转。
//   - protocol.go：Position、Range、Diagnostic、Location、ParseHover、Signature / ParseSignatureHelp 等。
//   - *_test.go：行为测试（4 个文件）。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package lsp
