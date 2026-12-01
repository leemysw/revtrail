// Package mergeui 提供三方合并冲突解决编辑器：冲突块定位、逐块接受/忽略/重置、同步滚动、展示公共祖先与应用写回。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - merge.go：Window 状态、三方内容初始化、冲突范围锚定、应用结果与三栏界面绘制。
//   - gutter.go：三方合并槽位的逐块接受 / 忽略 / 重置交互按钮。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package mergeui
