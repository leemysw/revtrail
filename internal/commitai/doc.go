// Package commitai 调用 OpenAI 兼容接口生成提交信息与选词翻译。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单：
//   - client.go：Client.Models、Client.Generate、Client.TranslateStream 与 DefaultTargetLanguage：模型列表、提交信息与流式选词翻译。
//   - *_test.go：行为测试（1 个文件）。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package commitai
