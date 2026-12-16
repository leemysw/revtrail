// Package mdview 提供 Markdown 的预览渲染、GitHub HTML 补充、纯 Go TeX/Typst 数学公式排版、Mermaid / DOT 图形绘制、大纲与字数统计、并排滚动同步以及源码写作辅助。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - state.go：Host 回调端口、State 每文档状态与 Markdown 视图渲染入口。
//   - github.go：按 GitHub 显示的 HTML 块、details 折叠、徽章图片行、任务清单勾选、行内代码路径跳转与链接右键菜单。
//   - math.go：基于 untie 的纯 Go TeX / Typst 数学公式排版与绘制。
//   - diagram.go：```mermaid / ```dot 代码块画成图（排版在 internal/diagram），随宽度缩放、随主题配色，画不出时显示源码与原因。
//   - outline.go：按缓冲版本缓存的标题大纲与词数 / 字符 / CJK 统计。
//   - edit.go：Markdown 源码模式的列表/引用续行、Tab 缩进、选区符号包裹与智能粘贴 URL。
//   - sync.go：「编辑器和预览」并排布局的双向滚动同步。
//   - annotate.go：长文阅读排版主题、阅读工具栏、荧光笔选区批注与带高亮段落渲染。
//   - *_test.go：行为测试（1 个文件）。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package mdview
