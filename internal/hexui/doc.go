// Package hexui 提供只读十六进制文件查看器的界面与交互：按页异步加载、选择与键盘移动、偏移跳转、字节/文本查找与复制。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - hexui.go：State 分页缓存、Control 选区/查找状态、View 绘制以及 Jump / Find / Copy 交互。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package hexui
