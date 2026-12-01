// Package arch 只有测试：检查模块形状与依赖方向（根目录只放入口、依赖白名单 DAG、只有 app/platform 用窗口 API、纯领域包不引 UI、ObjC FFI 只在 platform、没人依赖 app、git 命令只在 internal/git 启动、颜色只在 theme），以及 L2 / L3 文档协议与测试文件数是否齐全。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - *_test.go：行为测试（1 个文件）。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package arch
