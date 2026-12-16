// Package annotations 负责 Markdown、PDF 与 HTML 阅读批注的数据模型与本机持久化（经 internal/appdir 存放在用户配置目录，不修改原文件）。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - store.go：Color / Kind / Rect / Entry 模型与 Load / Save / Rename / SortEntries / NewID 原子持久化。
//   - *_test.go：行为测试（1 个文件）。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package annotations
