// Package diagram 把 Markdown 里的 Mermaid（流程图、时序图、状态图、类图）与 DOT 图排成可绘制的形状与文字，不依赖界面。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - diagram.go：Diagram / Shape / Label 模型、Measure、Layout 按图的种类分派。
//   - graphviz.go：调用 go-graphviz（纯 Go 的 wasm 版）排版，解析 xdot JSON 并换算成形状与文字；DOT 代码块。
//   - graph.go：流程图、状态图、类图共用的图模型、节点尺寸、生成 DOT，以及按 Mermaid 样子画节点、边、箭头与分组。
//   - flowchart.go：Mermaid flowchart / graph 解析与文字清理。
//   - state.go：Mermaid stateDiagram 解析。
//   - class.go：Mermaid classDiagram 解析。
//   - sequence.go：Mermaid sequenceDiagram 解析与自排版。
//   - *_test.go：行为测试（1 个文件）。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package diagram
