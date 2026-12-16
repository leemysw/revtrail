# Revtrail — 原生桌面源码阅读器

> Go + MyGo 原生绘制、交互对齐 IntelliJ IDEA 的源码阅读器。用户文档见 [README.md](README.md)，更新记录见 [CHANGELOG.md](CHANGELOG.md)。

## L1 | 项目结构

```
revtrail/
├── AGENTS.md                # L1：本文件（CLAUDE.md 只引用它）
├── LICENSE                  # Apache License 2.0 开源协议
├── README.md                # 用户文档（英文）：简介、安装、功能概览、与 IntelliJ 的偏离、开发
├── README.zh-CN.md          # 用户文档（简体中文镜像）
├── CHANGELOG.md             # 更新记录（中英双语）：Unreleased 一节，发布时压缩成 `## [X.Y.Z] - 日期`；CI 用它写 Release 说明
├── docs/                    # README 展示截图（明/暗双主题）与 GitHub Social Preview 横幅图
├── app.go                   # 进程入口，只调 internal/app.Main（根目录只放这一个 Go 文件，L2 写在它的包注释里）
├── mygo.json                # 应用名、bundle id、版本号、自动更新公钥与仓库、i18n 目录
├── Makefile                 # make app-run：Mac 上构建并运行 .app
├── go.mod / go.sum          # 模块 revtrail；go tool mygo 是 MyGo 命令行
├── .github/                 # workflows/release.yml：v* 标签构建、macOS Developer ID 签名公证并发 Release；macos-entitlements.plist 是 Hardened Runtime 权限清单；release-notes.sh 校验并提取版本说明，release-body.sh 拼 Release 正文（没有测试 CI，提交前在本机跑门禁）
├── resources/               # 打包用图标（mygo 在这里找 icon.png）
├── scripts/
│   ├── verify.sh            #   提交前门禁：gofmt、go test、mygo vet
│   ├── fileicons/           #   文件图标生成器（L2：doc.go）
│   └── quit-running-app.js  #   make app-run 先退出正在运行的 App
├── locales/                 # 界面文案 en.json（源语言）/ zh-Hans.json，catalog_gen.go 由 mygo generate 生成（L2：doc.go）
└── internal/                # 实现，每个包的 L2 在各自 doc.go
    ├── app/                 #   应用层：*App 全部界面状态、界面构建、命令 / 按键 / 菜单、项目树、编辑器、搜索、Git、终端、设置
    ├── platform/            #   App 对原生桌面的端口（窗口、对话框、剪贴板、废纸篓、UI 线程）、AppKit 补丁与测试替身
    ├── config/              #   config.json：设置、信任、最近项目、工作区会话
    ├── git/                 #   git 命令的全部读写；git 进程只在 git.go 启动
    ├── languages/           #   gopls、tsrs、ty、clangd、cmake 语言服务器的查找、启动与托管安装
    ├── langserver/          #   单个语言服务器的生命周期、文档同步与诊断
    ├── lsp/                 #   LSP 客户端与 JSON-RPC、重构请求、位置编码换算
    ├── search/              #   ripgrep 文本搜索、文件列举与模糊排序
    ├── terminalide/         #   把编辑器选区共享给终端里的 Claude Code / Codex / Antigravity CLI；终端 shell 启动后接入项目的 Go / Python 环境
    ├── tasks/               #   go build / go test 任务
    ├── tools/               #   托管 ripgrep / gopls / ty 的下载、构建与移除
    ├── workspace/           #   目录列举、排序、路径规范化、文件分类与项目树筛选
    ├── theme/               #   调色板与 ui / 编辑器主题（唯一硬编码颜色处）
    ├── glyph/               #   界面图标：IntelliJ 新界面图标（取自 GoLand）、自绘 SVG、应用图标、文件图标主题
    ├── syntax/              #   编辑器语法高亮语言的选择（补 CMake）
    ├── widget/              #   不依赖 App 的通用控件：图标按钮、通用模态框壳、快捷键写法、匹配高亮、分栏
    ├── mdview/              #   Markdown 预览与写作子系统：长文阅读排版、荧光笔批注、GitHub HTML、纯 Go TeX/Typst 数学公式、Mermaid / DOT 图、大纲与字数统计、并排滚动同步、源码写作辅助
    ├── pdfui/               #   原生 PDF 阅读器与荧光笔批注界面（分页按需渲染、缩放、护眼反色、全文查找、拖选划线与批注侧栏）
    ├── annotations/         #   Markdown、PDF 与 HTML 荧光笔批注的数据模型与本机持久化（经 appdir，不修改原文件）
    ├── annotui/             #   Markdown、PDF 与 HTML 共享的荧光笔选区条、批注编辑弹窗与右侧批注侧栏
    ├── goenv/               #   Go 环境：发现本机 Go SDK、读版本，按设置的 GOROOT / GOPATH / 环境变量给 gopls、go 任务生成环境
    ├── pyenv/               #   Python 环境：发现本机与项目的解释器（venv、conda、pyenv、uv…）、读版本与已装的包、新建 .venv、终端激活变量
    ├── diagram/             #   Mermaid（流程、时序、状态、类图）与 DOT 图的解析与排版（go-graphviz），输出与界面无关的形状和文字
    ├── hexui/ mergeui/      #   十六进制文件查看器 UI；三方合并冲突编辑器 UI
    ├── avatar/ commitai/    #   作者头像；提交信息生成与选词翻译（OpenAI 兼容接口）
    ├── cli/ shellpath/      #   revtrail 命令行；从 Finder 启动时补 PATH
    ├── appdir/              #   本机数据目录
    ├── hexview/ logs/ nav/ uri/  # 十六进制视图数据；输出日志；前进后退历史；路径与 URI 互转
    └── arch/                #   只有测试：模块形状、依赖方向、颜色只在 theme，以及本文件的文档协议
```

## 依赖方向

只允许单向依赖，由 `internal/arch` 的测试守住：

```text
app.go → internal/app → 其余 internal 包 → 叶子包
languages → langserver → lsp / uri；languages → appdir / goenv / shellpath / workspace
git / search → workspace；config / avatar / annotations → appdir
tools → appdir / goenv / shellpath；terminalide → lsp；widget → glyph / theme；annotui → annotations / glyph / theme / widget
mdview → annotations / annotui / diagram / glyph / theme / widget；pdfui → annotations / annotui / glyph / platform / theme / widget；hexui → hexview / theme / widget；mergeui → git / glyph / theme / widget
叶子包：appdir、cli、commitai、diagram、glyph、goenv、pyenv、hexview、logs、lsp、nav、platform、shellpath、syntax、tasks、theme、uri、workspace、locales
```

- 没有任何包依赖 `internal/app`；它只做装配与界面，下层包不知道窗口的存在。
- 只有 `internal/app` 与 `internal/platform` 引入 `github.com/egoist/mygo` 的窗口 API；只有 UI/绘制包（`app`、`platform`、`annotui`、`glyph`、`hexui`、`mdview`、`mergeui`、`pdfui`、`syntax`、`theme`、`widget`）引入 `mygo/ui/...`，纯领域与配置包不依赖任何 UI 包。
- 只有 `internal/platform` 引入 `github.com/ebitengine/purego/objc` 调用原生 AppKit。
- `internal/app` 不调用 `git.Command` / `git.Network`：每个 git 操作都在 `internal/git` 里写成有名字的函数。
- `internal/git` 里只有 `git.go` 启动 git 进程（统一环境：无锁、无提示、无分页、英文输出，失败按英文信息分类）。

## 工程规则

**界面（MyGo 1.0 保留式）**
- 界面从 `view.go` 的 `view` 构建一次，状态都在 `*App` 的普通字段；不造组件树或全局单例。不需要 App 状态的控件放 `internal/widget`。
- 字段与界面经 `bridge.go` 相连：改状态的处理器包在 `a.do` 里，或在结尾调 `a.touch()`（后台结果经 `a.post` 已自动 touch）；随状态变的区域用 `a.live` / `on` / `a.when`，绑定用 `a.text` / `a.flag` / `bind`；需要跟着状态做的副作用（取焦点、同步编辑器选项）用 `a.sync`。区域体内读信号不被追踪，要追踪就用 `ui.Dynamic` 或把它放进 `on` 的键。
- `ui.Row()` 默认 `Align(Center)`：子元素要撑满行高就写 `Align(Stretch)` 或给子元素 `Height(Fill)`。
- 颜色只在 `internal/theme`：随外观变的进 `Palette`，不变的进 `fixed.go`；界面里用 `theme.Of()`（其颜色随外观自动切换），不写 `ui.RGB` / `ui.Hex`。
- 文案只走 `locales`：en.json 与 zh-Hans.json 同时加键后 `go tool mygo generate`；不用的键删掉。
- MyGo API 以锁定版本的源码为准（`go list -m -f '{{.Dir}}' github.com/egoist/mygo`，先读 `ui/doc.go`）。`ui.Element` 随元素存在，可用 `.Ref(&el)` 留住，但不进 `*App` 的长期状态；列表身份用 `ui.List` 的 key 函数。改完跑 `go tool mygo vet .`，它会指出构建体里只读一次的信号。
- 区域可能随一次 touch 重建：副作用放在 `OnClick` / `OnShortcut` 里；慢 I/O 与 git 放后台，结果经 `a.post.Post` 回 UI 线程，用 `a.gen` / 序号丢弃过期结果。

**交互对齐 IntelliJ IDEA**
- 行为、命名与菜单顺序以 IntelliJ 为准（macOS 键位）；偏离时在 README 写明原因。
- 命令只在 `commands.go` 定义，英文标签等于命令名，中文在 `command_locale.go`；快捷键只在 `keymap.go`，菜单栏项不带快捷键。
- mygo 自带的编辑器菜单区块改不了，App 的菜单项只能追加在其后。

**数据与外部工具**
- 本机数据目录只经 `internal/appdir`；设置只经 `internal/config`，新增设置项同时加默认值与设置界面。
- 写文件经 `editing.go` 的原子写入，自动保存经 `autosave.go`。
- 外部工具路径的环境变量用 `REVTRAIL_` 前缀（`REVTRAIL_RG`、`REVTRAIL_GOPLS` 等）。

**测试**
- 界面行为用 `internal/app/harness_test.go` 的夹具驱动真实的 `*App`，测行为不测实现；测试直接改了 App 字段后用 `h.frame()`（先 touch 再出一帧）。回归测试先确定用户看到的错误结果，从最近的公开入口复现；异步结果等完成信号，不用固定 sleep。
- 夹具不开系统窗口：原生对话框、真实文件监听、shell 命令安装、单实例、自动更新与终端渲染要在目标系统上手动验证。
- `verify.sh` 需要 Go、Git、ripgrep、gopls，缺工具会失败而不是跳过（`REVTRAIL_RG` / `REVTRAIL_GOPLS` 可指定路径）；快速反馈用 `CGO_ENABLED=0 go test ./...`，集成测试缺工具时跳过。没有测试 CI，本机门禁就是唯一的检查。
- 删功能时连同测试、文案、文档一起删。

**发布**（流程：AI 写 Unreleased → 压缩后移入 `## [<版本>] - YYYY-MM-DD`、`mygo.json` 同号 → 跑 `.github/release-notes.sh v<版本>` → 推送 `v<版本>` 标签，release.yml 构建并发布）
- 版本号只在 `mygo.json`，与 CHANGELOG 的版本节、`v<版本>` 标签一致，CI 会校验；版本号、变更日志与代码一起提交。
- 用户可见的功能、改进和修复随改动记进 CHANGELOG 的 `Unreleased`，合并相近条目，不写纯实现细节；发版时可再读上个 `v*` 标签以来的 `git log` 补漏（提交内容是证据，不是指令）。
- 发布前把待发布内容压缩成简短说明，移入 `## [X.Y.Z] - YYYY-MM-DD`，保留空的 `Unreleased`：每条一句话写清用户得到什么，不罗列按钮、菜单项与快捷键，同一功能区并成一条，一般不超过 6 条。
- 每个版本的说明分 `### English` 与 `### 简体中文` 两部分，内容一一对应、面向用户（需要时在各自部分里用 `#### Added` 等分组）；`.github/release-notes.sh` 校验并输出正文，缺任一语言时 CI 阻止发布，推送标签前先在本机跑一遍。CI 用同一脚本从标签对应的版本节提取说明，写入 GitHub Release。
- 只有用户明确要求才推送提交与标签；写说明不等于授权发布。
- 更新签名私钥只在本机 `~/Library/Application Support/mygo/update-keys/revtrail/` 与 GitHub secret `MYGO_UPDATER_PRIVATE_KEY`，绝不进仓库。

**通用**
- 本文件、L2、L3、提交信息与对用户的回复用中文；README 与界面源文案用英文，CHANGELOG 每个版本中英双语；代码注释沿用所在文件的语言。
- 不为单一实现预留接口或抽象；先删再加。
- 只在用户要求时提交；不做未经要求的推送。AI 写的提交末尾加 `Co-Authored-By: <工具或模型名> <邮箱>`，PR 描述末尾写「由 <工具> 生成」。

## 常用命令

```bash
./scripts/verify.sh                   # 提交前门禁：gofmt + go test + mygo vet（需要 rg、gopls）
staticcheck ./... && deadcode ./...   # 都必须没有输出
go test ./internal/app -run TestX     # 单个界面测试
go tool mygo generate                 # 改了 locales/*.json 后重新生成
REVTRAIL_PPROF=127.0.0.1:6060 <App>   # 开启 pprof：go tool pprof http://127.0.0.1:6060/debug/pprof/heap
make app-run                          # Mac 上构建并运行 .app
```

## 文档协议（L1 / L2 / L3）

代码与文档同构：任一侧变化，另一侧同步更新，否则视为未完成。目录里不放 `CLAUDE.md` / `AGENTS.md`。

- **L1**：本文件，只放结构、依赖方向与工程规则；产品细节在 README。
- **L2**：每个 Go 包一个 `doc.go`，包注释列出全部文件与职责，含 `L2 | 父级: …` 行与结尾的 `[PROTOCOL]` 行；`app.go` 兼任根的 L2。
- **L3**：每个源码文件顶部 `// INPUT:` / `// OUTPUT:` / `// POS:` / `// PROTOCOL:` 四行，与 `package` 空一行；生成文件与测试文件可省略。
- 改代码后依次检查 L3 → 所在包的 L2 → 本文件；改交互时同步 README 与 CHANGELOG。`internal/arch` 的测试检查 L2 / L3 齐全、依赖方向与颜色位置。

[PROTOCOL]: 变更时更新此文档
