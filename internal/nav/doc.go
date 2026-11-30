// Package nav 保存阅读位置的后退 / 前进历史与最近位置。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - history.go：History：前进 / 后退栈，按文件删除与上限。
//   - places.go：Places：最近去过或改过的位置，相邻的合并（Recent Locations、Last Edit Location）。
//   - *_test.go：行为测试（2 个文件）。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package nav
