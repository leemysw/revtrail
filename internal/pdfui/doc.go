// Package pdfui 提供基于原生 PDF 引擎（internal/platform.PDFDoc）的高清 PDF 阅读器界面与荧光笔划线批注交互：按需分页渲染、缩放/适应宽度、夜间护眼反色、全文查找、拖选与多色批注侧栏。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - pdfui.go：Host 回调端口、State 阅读与批注状态、View 完整阅读器界面（工具栏、查找条、页面流、选区高亮、批注侧栏与编辑弹窗）。
//   - *_test.go：行为测试（1 个文件）。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package pdfui
