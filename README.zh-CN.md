<div align="center">

<img src="resources/icon.png" width="96" height="96" alt="Revtrail 图标" />

# Revtrail

**Read the code. Follow the idea.**

基于 Go 与 [MyGo](https://github.com/egoist/mygo) 原生绘制的轻量桌面源码阅读器 —— 交互与键位对齐 IntelliJ IDEA，集项目树、LSP 代码智能、多仓库 Git、Markdown 数学公式预览与 AI 编码终端于一体。无 Electron 负担。

[English](./README.md) · **简体中文**

[![Latest Release](https://img.shields.io/github/v/release/leemysw/revtrail?style=flat-square&label=release)](https://github.com/leemysw/revtrail/releases/latest)
[![Release Build](https://img.shields.io/github/actions/workflow/status/leemysw/revtrail/release.yml?style=flat-square&label=release%20build)](https://github.com/leemysw/revtrail/actions/workflows/release.yml)
[![License](https://img.shields.io/github/license/leemysw/revtrail?style=flat-square)](./LICENSE)
[![Platforms](https://img.shields.io/badge/platform-macOS%20%7C%20Windows%20%7C%20Linux-blue?style=flat-square)](https://github.com/leemysw/revtrail/releases/latest)
[![Go Version](https://img.shields.io/badge/Go-1.27%2B-00ADD8?style=flat-square&logo=go&logoColor=white)](https://go.dev/)

[下载安装](#下载安装) · [核心功能](#核心功能) · [快捷键](#快捷键) · [更新日志](./CHANGELOG.md) · [本地开发](#本地开发)

<br />

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/screenshots/revtrail-dark.png" />
  <source media="(prefers-color-scheme: light)" srcset="docs/screenshots/revtrail-light.png" />
  <img src="docs/screenshots/revtrail-dark.png" alt="Revtrail 桌面界面：项目树、带 LSP 诊断的 Go 代码编辑器与实时 Markdown 预览" width="100%" />
</picture>

</div>

---

## 为什么选择 Revtrail？

- **原生速度，极低内存** — 纯 Go 原生渲染，不依赖 Electron 或 Chromium；在 macOS 上切到后台、最小化或被遮挡的窗口会自动释放大部分绘制内存。
- **保留 IntelliJ IDEA 肌肉记忆** — 界面交互、命令命名、GoLand 新界面视觉与 macOS 快捷键全面对齐 IntelliJ IDEA，无需漫长全量索引即可秒开阅读。
- **单窗口覆盖源码阅读与评审全流程** — 项目树、多标签分屏、`ripgrep` 全局检索、LSP 跳转与重构、多仓库 Git 日志与三方合并、GitHub 风格 Markdown 数学公式与图形预览、十六进制查看器，以及原生集成 AI 编码代理的终端。

## 下载安装

前往 [GitHub Releases](https://github.com/leemysw/revtrail/releases/latest) 下载对应平台的最新安装包：

| 平台 | 架构 | 安装包 |
| --- | --- | --- |
| **macOS** | Apple Silicon (`arm64`)、Intel (`amd64`) | `.dmg` / `.tar.gz` |
| **Windows** | `x64`、`arm64` | 安装程序 `.exe` / `.tar.gz` |
| **Linux** | `x64`、`arm64` | `.deb` / `.tar.gz` |

- 正式版支持 **增量自动更新**。
- 可在应用内安装 `revtrail` 命令行工具，直接在终端中打开任意目录或文件。
- **签名提示**：macOS 版本尚未公证、Windows 安装包未签名，首次运行可能出现 Gatekeeper 或 SmartScreen 提示。

## 核心功能

### 工作区与代码导航
- **一目录一窗口** — 自动恢复上次关闭时的标签页、分屏布局与工作区状态。
- **项目树** — IntelliJ 风格文件操作、彩色文件类型图标，以及贴合 Finder 习惯的复制快捷键。
- **快速跳转** — Search Everywhere（`双击 Shift`）、Go to File、Go to Symbol、File Structure（`Cmd+F12`）、最近文件（含工具窗口，再按 `Cmd+E` 只看编辑过的文件）、最近位置、上次编辑位置、书签、前进/后退历史与 Find Action（`Cmd+Shift+A`）。
- **极速检索** — 文件内查找与基于 `ripgrep` 的跨工作区全文搜索。

### 代码智能与重构（LSP）
直接复用 `PATH` 中的语言服务器，或在设置中一键托管安装：

| 语言 | 语言服务器 |
| --- | --- |
| **Go** | `gopls`（支持应用内托管安装） |
| **TypeScript / JavaScript** | `tsrs`（支持应用内托管安装） |
| **Python** | `ty`（支持应用内托管安装） |
| **C / C++ / Objective-C** | `clangd` |
| **CMake** | `cmake-language-server` |

- **Go 环境** — 同 GoLand 的 Go 设置：从本机找到的 Go SDK（`~/sdk` 下载的、go 命令拉取的工具链、Homebrew、goenv、gvm 等）中选择 GOROOT，或按文件夹添加，并设置 GOPATH 与 `GOPROXY` 等模块变量。gopls、Go 构建 / 测试、托管安装 gopls 以及新开的终端都使用这套环境。
- **Python 解释器** — 同 PyCharm 的 Python Interpreter 设置，按项目选择：“自动”使用项目的 `.venv`，也可以从本机找到的解释器（virtualenv、conda、pyenv、uv、Poetry、Homebrew、python.org 等）中选，或按文件夹添加。ty 在它的环境里解析导入，新开的终端自动激活它（在 shell 启动文件之后，提示符也会显示），面板列出已装的包；项目没有环境时可一键新建 `.venv`。在终端里装包或新建 `.venv` 后会自动刷新。
- **导航与检查** — 跳转到定义（`Cmd+B` / `Cmd`+点击；在声明处改为显示用法，同 IntelliJ 的 Go to Declaration or Usages）、跳转到实现、跳转到类型声明、查找用法（`Alt+F7`，在 Find 工具窗口中列出并预览代码）与显示用法（`Alt+Cmd+F7`，在光标处弹出列表）、调用层级/调用者、快速定义（`Cmd+Y`）、参数信息（`Cmd+P`）、悬浮文档与实时诊断。
- **代码重构** — 重命名、Refactor This、提取变量/方法、内联、上下文操作、优化导入与格式化代码（随语言服务器能力提供）。

### Git 与代码评审
- **多仓库支持** — 单窗口同时管理包含多个 Git 仓库的工作目录，自动跟随当前编辑文件切换所属仓库。
- **提交与差异评审** — 支持按文件与 Hunk 粒度勾选提交、内联差异切换、Git Blame 逐行标注、文件历史、与分支对比，以及独立**三方合并冲突编辑器**。
- **完整 Git 工作流** — IntelliJ 风格 Git 日志（分支图与文本/分支筛选）、分支管理、Smart Checkout、交互式变基、储藏（Stash）、工作树（Worktrees）、远程仓库、克隆、拉取与推送。这些操作的结果与错误会像 IntelliJ 一样进入右侧工具窗口条顶部的 **Notifications** 工具窗口：窗口未打开时以气泡弹出，铃铛上标出未读。
- **AI 生成提交信息** — 可在设置中接入任意 OpenAI 兼容接口自动生成 Commit Message。

### 多格式预览与 Markdown 写作
- **GitHub 风格 Markdown** — 舒适长文阅读排版（可调字号与舒适/宽屏栏宽）、五色荧光笔划线与批注（仅保存在本机，不修改原文件）及可折叠批注侧栏点击跳转、并排同步滚动、预览内直接勾选任务清单、行内代码路径点击直达源码（`file:line`、`file#Lline`、`file.md#heading`）、链接右键菜单、纯 Go **TeX / Typst 数学公式**渲染、**Mermaid**（流程图、时序图、状态图、类图）与 **Graphviz DOT** 图在预览中原生绘制、File Structure 标题大纲、状态栏词数与中文字数统计，以及源码写作辅助（列表与引用续行、`Tab` 缩进、选区符号包裹、粘贴 URL 自动成链）。
- **丰富预览能力** — macOS 原生 PDF 阅读器（支持高清分页渲染、缩放/适应宽度、夜间护眼反色、页内查找 `Cmd+F` 与五色荧光笔划线批注侧栏；Windows 经 WebView2 预览）、SVG 预览、HTML 网页视图预览、图片查看，以及任意二进制文件的**十六进制查看器（Hex Viewer）**。
- **AI 选词翻译** — 复用「设置 › AI」中已配置的 OpenAI 兼容模型服务，在 Markdown 预览、PDF 预览与代码编辑器中划选词句即可流式翻译，支持切换目标语言（简体中文 / English / 日本語）、一键复制译文或直接将译文存为荧光笔批注。
- **一键切换** — 按下 **`Cmd+I`** 即可像 Typora 一样在 Markdown、SVG、HTML 的源码与预览间瞬时切换。

### 终端、任务与 AI 编码代理
- **内置终端** — 多标签，并可像 IntelliJ 一样分成左右或上下排列的标签组：`Cmd+D` / `Cmd+Shift+D` 或标签右键菜单的「Split Right」/「Split Down」在旁边新开终端，把标签拖到某组的边缘即在那一侧分出新组，拖到组中间或标签条上则并入该组；在输出与回滚记录中查找（`Cmd+F`）、滚轮/触控板滚动速度调节、失焦面板淡化，以及终端响铃/等待通知；可通过工具窗口选项或工具条按钮右键菜单的「移动到」，或把工具条按钮拖到右侧工具条，放到编辑区右侧，同时在下方打开 Git 工具窗口。`Cmd`+点击文件链接（打印出的路径、`file://` 超链接，或 Codex 输出的 `vscode://file/…` 等编辑器链接）会在 Revtrail 中打开并定位到对应行；项目内的目录会在项目视图中选中。
- **AI 编码代理集成** — 一键启动 **Claude Code**、**Codex CLI**、**GitHub Copilot CLI** 与 **Antigravity CLI**，并支持将编辑器当前选区实时共享给 Claude Code、Codex 与 Antigravity CLI（后两者需在「设置 › 终端」中安装用户钩子）。
- **Go 构建与测试任务** — 内置 `go build` / `go test` 任务运行与完成/失败系统通知。

### 原生外观与双语界面
- **GoLand 新界面风格** — 提供深色与浅色双主题，自动跟随系统强调色、对比度与字号。
- **中英双语** — 原生内置 **English** 与 **简体中文** 界面。

## 快捷键

所有命令均可通过 **Find Action**（`Cmd+Shift+A`）搜索并查看快捷键，完整键位表见应用内「设置」。

| 快捷键（macOS） | 功能 |
| --- | --- |
| `双击 Shift` | Search Everywhere（全局搜索） |
| `Cmd+Shift+A` | Find Action（查找操作） |
| `Cmd+Shift+O` / `Cmd+P` | 跳转到文件（LSP 文件中 `Cmd+P` 显示参数信息） |
| `Cmd+F12` | File Structure（代码符号与 Markdown 标题大纲） |
| `Cmd+E` / `Cmd+Shift+E` | 最近文件 / 最近位置 |
| `Cmd+Shift+Backspace` | 上次编辑位置 |
| `F3` / `Cmd+F3` | 添加或取消书签 / 查看全部书签 |
| `Cmd+Y` | 快速定义（Quick Definition） |
| `Alt+Cmd+B` / `Ctrl+Shift+B` | 跳转到实现 / 跳转到类型声明 |
| `Cmd+I` | 切换源码与预览（Markdown、SVG、HTML） |
| `Alt+Cmd+C` / `Cmd+C` | 项目树中复制路径 / 复制文件本身 |
| `Alt+Shift+Cmd+C` | 复制相对路径（相对项目根） |
| `Backspace` / `Delete` | 项目树中删除选中的文件（确认后移到废纸篓） |

<details>
<summary><strong>与 IntelliJ IDEA 的主动差异说明</strong></summary>

- **菜单栏不显示快捷键**，避免系统菜单劫持编辑器或终端按键。
- **Git 工具窗口 `+`** 会在编辑器标签页中打开 Git 日志。
- **工具窗口位置**：只有 Terminal 工具窗口可以移动，且只能放在底部或右侧；Git 工具窗口固定在底部，Notifications 固定在右侧。
- **Show My Branches** 以最新提交作者为判断依据识别「我的分支」。
- **Merge…** 与 **Rebase…** 直接输入目标分支名，不弹出 IntelliJ 的完整选项对话框。
- **Git 菜单**不含 Shelve、GitHub 与 VCS Operations；Patch 子菜单直接复制补丁到剪贴板而非保存文件。
- **额外快捷键**：`Cmd+I` 切换预览/源码模式；项目树中 `Alt+Cmd+C` 类似 Finder「拷贝路径名称」（同时保留 IntelliJ 的 `Shift+Cmd+C`），`Cmd+C` 复制文件本身以便直接粘贴到 Finder。
- **`Cmd+P`** 在受语言服务器支持的文件中显示参数信息，其余场景下用于跳转到文件。
- **书签**固定记录原始行号，不会随上方行增删动态偏移。
- **LSP 重构**：重命名通过弹窗输入新名称（无预览面板），重新格式化作用于整个文件。

</details>

## 本地开发

需要 **Go 1.27.5** 及以上版本（运行完整校验需本机安装 `git`、`ripgrep` 与 `gopls`）。

```sh
go tool mygo dev        # 启动开发模式（支持热重载）
make app-run            # macOS：构建并运行 Revtrail.app
go tool mygo build      # 生成正式构建产物至 build/
./scripts/verify.sh     # 提交前门禁：gofmt、go test、mygo vet
REVTRAIL_PPROF=127.0.0.1:6060 <app binary>   # 在本地回环地址开启 pprof
```

- 代码结构、依赖方向与工程规范详见 [AGENTS.md](./AGENTS.md)。
- 历史版本变更见中英双语 [CHANGELOG.md](./CHANGELOG.md)。

## 开源协议

本项目基于 [Apache License 2.0](./LICENSE) 开源。
