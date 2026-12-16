# Changelog

User-facing changes, newest first. Each release has the same notes in English and Simplified Chinese.

## Unreleased

## [1.2.1] - 2026-12-16

### English

- Softer default light and dark palettes plus four built-in color themes in Settings › Appearance (IntelliJ, YouMind, Charcoal Atelier, and Juniper Smoke), each pairing light and dark schemes across the interface, editor, terminal, and reader.
- Highlighter annotations and AI selection translation now also work in HTML previews: highlight passages in five colors, attach notes, jump from the annotation sidebar, and translate selections without modifying the HTML file.
- Improved Markdown, PDF, and HTML highlight styling and Markdown reading layout: vivid five-color fills with matching colored underlines, preserved original text color when highlighted, automatic selection clearing, cleaner sidebar cards, and tighter Markdown paragraph and list alignment.
- Fixed split-pane theme scoping so primary actions, modal overlays, and accent indicators inside editor and tool panes display the window's accent color immediately instead of appearing gray until hovered.
- macOS releases are now signed with Developer ID and notarized by Apple, avoiding Gatekeeper warnings on first launch and repeated Keychain prompts across updates.

### 简体中文

- 全面柔化默认明暗配色，并在「设置 › 外观」新增四套内置明暗成对配色主题（IntelliJ 柔化默认、YouMind、Charcoal Atelier 与 Juniper Smoke），统一联动界面、代码编辑器、终端与阅读预览。
- HTML 预览现已支持与 Markdown / PDF 一致的五色荧光笔划线、批注侧栏、点击跳转与 AI 选词翻译，批注保存在本机且不改动原 HTML 文件。
- 优化 Markdown、PDF 与 HTML 荧光笔观感及 Markdown 排版节奏：采用透亮五色底色配同色下划线、保持被划线文字原色不被染蓝、划线后自动清除原文选区，并收紧 Markdown 列表缩进与断行平衡。
- 修复分栏容器主题作用域泄漏问题：编辑区、工具窗口及批注弹窗内的主操作与强调色标识现在直接显示正常的主题强调色，不再呈灰白直到悬停才变色。
- macOS 正式发布包现已接入 Developer ID 签名与 Apple 公证，首次打开不再触发 Gatekeeper 拦截，升级版本后也不再反复弹出钥匙串密码框。

## [1.2.0] - 2026-12-16

### English

- Built-in PDF preview and improved Markdown reading: open PDFs directly with native macOS pagination, fit-width zoom, soft dark reading mode, and full-text search (with WebView2 fallback on Windows), and read long Markdown documents with adjustable font size and reading width.
- Five-color highlighter annotations for Markdown and PDF: highlight passages, attach notes, and jump to them from the annotation sidebar; annotations are stored locally without modifying source files.
- AI selection translation: translate selected words or passages with streaming output in Markdown previews, PDF previews, and the code editor using the AI service configured in Settings › AI, switch target languages, and save translations directly as highlight notes.

### 简体中文

- 新增内置 PDF 阅读预览并优化 Markdown 长文阅读体验：macOS 上采用原生 PDFKit 分页渲染，支持适应宽度、夜间护眼反色与全文查找（Windows 经 WebView2 预览），Markdown 预览支持调节字号与阅读栏宽。
- Markdown 与 PDF 预览支持五色荧光笔划线与批注：拖选文本即可高亮并添加文字批注，通过侧栏快速跳转，批注数据保存在本机且不改动原文件。
- 新增 AI 选词翻译：使用「设置 › AI」配置的服务，在 Markdown 预览、PDF 预览与代码编辑器中流式翻译选中文本，支持切换目标语言，并可将译文一键存为荧光笔批注。

## [1.1.4] - 2026-12-11

### English

- Antigravity CLI (`agy`) in the built-in terminal can include the editor selection with each prompt, as Claude Code and Codex do: install its hook in Settings › Terminal. It is also offered in the terminal's agent menu.
- Settings opens as a dialog over the project window, as IntelliJ's does: it stays in a full-screen window's space instead of opening a desktop of its own, and Escape closes it.

### 简体中文

- 内置终端里的 Antigravity CLI（`agy`）也能像 Claude Code、Codex 一样在每次提问时附上编辑器选区：在「设置 › 终端」中安装它的钩子即可。终端的代理菜单里也可以直接启动它。
- 设置像 IntelliJ 一样以对话框的形式弹在项目窗口上方：项目窗口全屏时，设置不再跳到单独的桌面空间，按 Esc 即可关闭。

## [1.1.3] - 2026-12-10

### English

- The editor draws IntelliJ's right margin at column 120, and Wrap Lines breaks long lines there; the column and the guide can be changed in Settings › Editor.
- Project tabs not chosen are parted by a line, and a tab's close button shows at its start under the pointer, as in IntelliJ.
- Fewer tooltips: they wait as long as IntelliJ's before showing, and names, paths, dates and buttons that already say what they do no longer repeat it.

### 简体中文

- 编辑器在第 120 列画出 IntelliJ 的右边界线，开启「自动换行」后长行在这里换行；列数和是否显示参考线可以在「设置 › 编辑器」里改。
- 未选中的项目标签之间有分隔线；鼠标悬停时，关闭按钮显示在标签左侧，与 IntelliJ 一致。
- 悬浮提示更少：等待时间与 IntelliJ 相同，已经能看清的名称、路径、日期和按钮不再重复弹出提示。

## [1.1.2] - 2026-12-10

### English

- The active project tab keeps its color under the pointer, and tabs not chosen light up as in IntelliJ; names and paths that are shown whole no longer repeat themselves in a tooltip, which now appears only when the text is cut off.
- The project tree now hides version control folders (.git, .hg, .svn, CVS) and leftovers such as `__pycache__`, `*.pyc` and `*~` by default, as IntelliJ does; Hidden names takes `*` patterns and semicolons too.

### 简体中文

- 鼠标悬停时，当前项目标签不再变成和其他标签同色，未选中的标签按 IntelliJ 的方式高亮；完整显示的名称和路径不再弹出重复的悬浮提示，只在文字被截断时才显示。
- 项目树默认隐藏版本控制目录（.git、.hg、.svn、CVS）以及 `__pycache__`、`*.pyc`、`*~` 等残留文件，与 IntelliJ 一致；「隐藏的名称」也支持 `*` 通配符和分号分隔。

## [1.1.1] - 2026-12-10

### English

- Find Usages now lists the results in a Find tool window at the bottom, grouped by file with a code preview beside them, as IntelliJ's; Show Usages (and Go to Definition on a declaration) shows them in a compact popup at the caret that closes when you click elsewhere.
- Clicking a pane in the settings sidebar now switches to it at once.
- Typing fast in a large file with unsaved changes no longer writes its recovery copy on every keystroke; the writes are merged, so less disk and CPU is used.

### 简体中文

- 查找用法改为在底部的 Find 工具窗口中按文件分组列出结果，旁边预览代码，与 IntelliJ 一致；显示用法（以及在声明处跳转到定义）改为在光标处弹出紧凑的列表，点击别处即关闭。
- 点击设置侧栏中的面板会立即切换过去。
- 在有未保存改动的大文件中快速输入时，不再每按一次键就写一次恢复副本，写入会被合并，磁盘与 CPU 占用更低。

## [1.1.0] - 2026-12-10

### English

- Revtrail moved to MyGo 1.0's retained UI: the window redraws only what changed, so it uses less CPU and stays responsive in large projects.
- Go and Python environments, as in GoLand and PyCharm: choose the Go SDK, GOPATH and Go variables, and each project's Python interpreter (venv, conda, pyenv, uv, Poetry…). gopls, ty, Go tasks and new terminals all use them, terminals start with the environment activated, and packages installed from the terminal are picked up.
- The Terminal splits into groups of tabs, side by side or stacked, by command or by dragging a tab, and can find text in its output and scrollback.
- The Markdown preview draws Mermaid diagrams (flowcharts, sequence, state and class diagrams) and Graphviz DOT diagrams in place of their code.
- Closer to IntelliJ IDEA: Recent Files lists the tool windows and can show edited files only, Find in Files previews the whole file at the match, hover documentation looks like Quick Documentation, the Git change marker popup and drag feedback match IntelliJ's, and the commit tree shows status by color alone.
- In the project view, Backspace deletes the chosen files after asking, and the relative path of the chosen files or the open file can be copied with IntelliJ's shortcut.

### 简体中文

- Revtrail 迁移到 MyGo 1.0 的保留式 UI：窗口只重绘变化的部分，CPU 占用更低，大项目中也更流畅。
- 新增与 GoLand、PyCharm 一致的 Go 与 Python 环境管理：可选择 Go SDK、GOPATH 与 Go 环境变量，并为每个项目选择 Python 解释器（venv、conda、pyenv、uv、Poetry 等）。gopls、ty、Go 任务和新开的终端都使用这套环境，终端打开即激活环境，在终端里装的包也会被自动发现。
- 终端可分屏为多组标签，左右或上下排列，可通过命令或拖动标签分屏，并能在输出和回滚记录中查找文字。
- Markdown 预览会直接画出 Mermaid 图（流程图、时序图、状态图、类图）和 Graphviz DOT 图，不再显示代码。
- 进一步对齐 IntelliJ IDEA：最近的文件弹窗列出工具窗口、可只看编辑过的文件；Find in Files 预览命中位置所在的整个文件；悬浮文档改为 Quick Documentation 的样式；Git 改动标记弹窗与拖动落点提示与 IntelliJ 一致；提交树只用颜色表示文件状态。
- 项目树中按 Backspace 会在确认后删除选中的文件，并可用 IntelliJ 的快捷键复制选中文件或当前文件的相对路径。

## [1.0.5] - 2026-12-08

### English

- The right tool window stripe is always shown, with a **Notifications** tool window at its top, as in IntelliJ IDEA: the results and errors of Git operations such as pull, fetch and push go there, showing as a balloon while it is hidden (errors stay until closed) and marking the bell until seen.
- The Terminal now draws in the editor's background, a visible separator line divides the editors from the tool windows on the right, and the Terminal's stripe button can be dragged between the left and right stripes.

### 简体中文

- 右侧工具窗口条常驻，顶部是与 IntelliJ IDEA 一致的 **Notifications** 工具窗口：pull、fetch、push 等 Git 操作的结果与错误都进入这里，窗口未打开时以气泡弹出（错误会一直保留到手动关闭），并在铃铛上标出未读。
- 终端改用编辑器背景色，编辑区与右侧工具窗口之间显示分割线，终端的工具条按钮可以在左右两侧工具条之间拖动。

## [1.0.4] - 2026-12-08

### English

- Go to Definition (`Cmd`+click, `Ctrl`+click on Windows and Linux) on a declaration now shows its usages, as IntelliJ's Go to Declaration or Usages: a single usage opens directly, several are listed.
- The Terminal tool window can move to the right of the editors, as in IntelliJ IDEA, keeping the Git tool window open below.
- File links in the terminal, including the `file://` and `vscode://file/…` links coding agents print, now open in Revtrail at their line instead of in another app; project folders are selected in the project view.

### 简体中文

- 在声明处跳转到定义（macOS 上 `Cmd`+点击，Windows / Linux 上 `Ctrl`+点击）改为显示其用法，与 IntelliJ 的 Go to Declaration or Usages 一致：只有一处用法时直接跳过去，多处时列出供选择。
- Terminal 工具窗口可以像 IntelliJ IDEA 一样移到编辑区右侧，同时在下方保留 Git 工具窗口。
- 终端里的文件链接（包括 AI 编码代理输出的 `file://` 与 `vscode://file/…` 链接）现在在 Revtrail 中打开并定位到对应行，不再跳到其他应用；项目内的目录会在项目视图中选中。

## [1.0.3] - 2026-12-03

### English

- Added Python language intelligence powered by Astral's `ty` (`1.0.0`), with one-click managed installation/removal in **Settings → Code Intelligence** (or via `$REVTRAIL_TY` / `PATH`).
- Skipped repositories whose tracked remote branch is `[gone]` during multi-repo Update Project, stripped raw `exit status` prefixes from Git error notices, added clear reporting for deleted upstream branches, and attached a **Show Output** action to Git errors.

### 简体中文

- 新增基于 Astral `ty`（`1.0.0`）的 Python 语言智能支持（`.py` / `.pyi`），支持在「设置 → 代码智能」中一键托管安装与移除（也可通过 `$REVTRAIL_TY` 或 `PATH` 指定）。
- 多仓库执行 Update Project 时自动跳过远端跟踪分支已删除（`[gone]`）的仓库；清理 Git 错误提示里的 `exit status` 原始前缀，识别远端分支已删除错误，并在错误通知旁提供「查看输出」按钮以查看完整报错。

## [1.0.2] - 2026-12-02

### English

- Aligned Git refresh and fetch with IntelliJ IDEA: consolidated per-repo status, branch and tracking into a single `git status --porcelain=v2 --branch` call, refreshed only dirty repositories with 150ms watch debouncing and cached remotes, added `--recurse-submodules=no`, `core.quotepath=false`, `log.showSignature=false`, `credential.helper=store` serial protection, and pruned-branch reporting.
- Added IntelliJ-aligned Git settings under **Settings → Version Control** (3-mode incoming commits check: Fetch / Lightweight `ls-remote` / Off, Fetch tags mode: Default / All / None, consolidated navigator Git status toggle, and shallow / no-remote badges in Directory Mappings).
- Aligned the **Git** menubar, branch popup and status bar: added **Unshallow Repository** (for shallow clones), **New Worktree… / Worktrees**, **Git Settings…**, branch popup **Fetch** and `ls-remote` incoming indicators, and status-bar progress for manual Git remote operations.

### 简体中文

- 全面对齐 IntelliJ IDEA 的 Git 刷新与 Fetch 机制：使用单条 `git status --porcelain=v2 --branch` 合并状态/分支/跟踪读取，仅局部刷新脏仓库并加入 150ms 监听防抖与远端配置缓存；Fetch 默认带 `--recurse-submodules=no`，统一注入 `core.quotepath=false` 与 `log.showSignature=false`，检测 `credential.helper=store` 时自动串行，并提示清理的失效远程分支数。
- 对齐「设置 → 版本控制」面板：新增三档待拉取提交检查（自动 Fetch / 轻量 `ls-remote` / 关闭）、拉取标签模式（默认 / 全部 / 不拉取），将导航器 Git 状态集中到版本控制页，并在目录映射行展示浅克隆与无远端提示。
- 对齐菜单栏 **Git** 菜单、分支弹窗与状态栏交互：补齐浅克隆时的 **拉取完整历史（Unshallow）**、**新建工作树 / 工作树** 与 **Git 设置…**，分支弹窗新增快捷 **Fetch** 与 `ls-remote` 未拉取标记，底部状态栏统一显示手动 Git 同步进度。

## [1.0.1] - 2026-12-01

### English

- Fixed Windows console windows flashing and stealing focus whenever `git`, `ripgrep`, language servers, or tasks run in the background by hiding subprocess console windows (`CREATE_NO_WINDOW`).
- Prevented redundant multi-repo `git fetch` and refresh storms (preserving fetch cooldown when switching repositories, suppressing self-generated `.git` watch events during background fetch, capping background fetch concurrency, and adding a Settings toggle for background Git fetch).

### 简体中文

- 修复 Windows 上后台执行 `git`、`ripgrep`、语言服务器与任务时反复弹出黑色控制台窗口并抢夺焦点导致界面狂闪的问题（为全部子进程补齐 `CREATE_NO_WINDOW` 隐藏标志）。
- 修复多仓库工作区下重复触发 `git fetch` 与刷新风暴的问题：切换已知仓库不再重置冷却时间、后台 Fetch 期间屏蔽自身写入 `.git` 引发的监听重刷、收敛后台并发上限，并在设置中新增「后台自动 Fetch」开关。

## [1.0.0] - 2026-12-01

### English

- First stable **1.0.0** release of Revtrail — a native Go desktop source code reader aligned with IntelliJ IDEA's workflow and keymap across macOS, Windows, and Linux.
- Core workspace, navigation, LSP intelligence (Go, TypeScript/JavaScript, C/C++, CMake), multi-repo Git with three-way merge, rich Markdown/math/SVG/HTML/Hex previews, and integrated AI-ready terminal are all ready for daily use.
- Removed the redundant top accent bar on focused split editor groups; the active tab's blue/gray underline already indicates focus as in IntelliJ IDEA.
- Added the Apache License 2.0 `LICENSE`, bilingual English/Simplified Chinese README with light/dark screenshots, and repository Social Preview artwork.

### 简体中文

- Revtrail 首个正式稳定版 **1.0.0** 发布：基于 Go 原生绘制、交互与键位对齐 IntelliJ IDEA 的跨平台（macOS / Windows / Linux）桌面源码阅读器。
- 完整具备工作区导航、多语言 LSP 代码智能（Go / TypeScript / C/C++ / CMake）、多仓库 Git 与三方合并、Markdown 数学公式/SVG/HTML/十六进制预览，以及集成 AI 编码代理的内置终端能力。
- 移除分屏聚焦编辑区顶部多余的蓝色指示条，直接以激活标签的蓝/灰底线区分焦点分屏，与 IntelliJ IDEA 一致。
- 补齐 Apache License 2.0 开源协议、中英双语 README（含随系统切换的明/暗实机截图）与仓库 Social Preview 横幅。

## [0.1.7] - 2026-12-01

### English

- Enhanced Markdown reading and writing with native TeX/Typst math rendering, interactive preview checkboxes, clickable workspace code references, File Structure heading outline, status-bar word/CJK count, and source-mode writing helpers.
- Completed Notifications settings (terminal waiting/bell, task completion/failure, sound, Dock badge and bounce) and Terminal settings (scroll speed and unfocused pane dimming).
- File saves and `.gitignore` updates now write atomically while preserving symlinks and permissions, and closing workspaces or removing managed `gopls` cleans up previews and language servers reliably.
- Fixed crashes in folderless windows and Quick Definition on unsaved lines, restored folder search, `.gitignore` actions, inline diff toggling, config shortcuts and workspace settings persistence, and resolved CRLF refactoring, UTF-8 column navigation, Git undo/discard and bookmark rename edge cases.
- Improved frame performance and bounded memory usage across the project tree, commands, Git log search, task output, avatars and Markdown previews.

### 简体中文

- 增强 Markdown 读写体验：支持纯 Go TeX/Typst 数学公式渲染、预览内直接勾选任务、行内代码路径直达源码、File Structure 标题大纲、状态栏词数/CJK 统计与源码写作辅助。
- 补齐通知设置（终端等待/响铃、任务完成/失败、提示音、Dock 徽章与弹跳）与终端设置（滚轮/触控板滚动速度与失焦终端淡化）的完整实现。
- 文件保存与 `.gitignore` 写入改为保留符号链接与权限的原子替换，并确保关闭工作区或移除托管 `gopls` 时可靠清理预览与语言服务。
- 修复未打开文件夹与未保存行快速定义的崩溃问题，修复文件夹搜索、`.gitignore` 操作、内联差异切换、配置快捷入口与工作区设置持久化，并解决 CRLF 重构、UTF-8 按列跳转、Git 撤销/回滚与书签重命名等边界问题。
- 优化项目树、命令表、Git 日志检索、任务输出、头像与 Markdown 预览缓存的渲染性能与内存上限。

## [0.1.6] - 2026-11-30

### English

- Cmd+I switches a Markdown, SVG or HTML file between its text and its preview, as Typora does.
- In the project view, Alt+Cmd+C copies the chosen items' paths, as Finder's Copy as Pathname, and Cmd+C copies the files themselves for Finder to paste.
- Go to Implementation(s) (Alt+Cmd+B) and Go to Type Declaration (Ctrl+Shift+B) join Go to Definition, and Quick Definition (Cmd+Y) and Parameter Info (Cmd+P) show a definition or a call's signature right at the caret.
- Bookmarks (F3, Cmd+F3), Recent Locations (Cmd+Shift+E) and Last Edit Location (Cmd+Shift+Backspace) take you back to where you read or edited, as in IntelliJ.

### 简体中文

- Cmd+I 在 Markdown、SVG、HTML 文件的源码与预览之间切换，与 Typora 一样。
- 项目树中 Alt+Cmd+C 复制选中项的路径（同 Finder 的“拷贝路径名称”），Cmd+C 复制文件本身，可在 Finder 中粘贴。
- 新增跳转到实现（Alt+Cmd+B）与跳转到类型声明（Ctrl+Shift+B）；快速定义（Cmd+Y）与参数信息（Cmd+P）直接在光标处显示定义或调用的签名。
- 书签（F3、Cmd+F3）、最近的位置（Cmd+Shift+E）与上一个编辑位置（Cmd+Shift+Backspace）带你回到读过或改过的地方，与 IntelliJ 一致。

## [0.1.5] - 2026-11-25

### English

- HTML files can be previewed beside or instead of the editor, as Markdown and SVG.
- Folders with several Git repositories work more like IntelliJ: the toolbar shows the branch of the file in the editor, and the log lists every repository's branches.
- The background fetch no longer blocks other Git actions, and Update Project and Fetch handle all repositories at once.
- Git keeps IntelliJ's pace: incoming commits are checked every 20 minutes, and status follows changes in .git instead of being re-read every few seconds.
- The log's text filter applies on Enter and highlights matches, file history keeps merges, and repositories in hidden or vendor folders are no longer picked up.
- File names in the commit panel and the log's filter field stay readable when space is short.

### 简体中文

- HTML 文件可以像 Markdown、SVG 一样在编辑器旁或单独预览。
- 包含多个 Git 仓库的文件夹更接近 IntelliJ：工具栏显示编辑器中文件所在仓库的分支，日志列出所有仓库的分支。
- 后台拉取不再阻塞其他 Git 操作，更新项目与获取同时处理所有仓库。
- Git 的节奏与 IntelliJ 一致：每 20 分钟检查一次新提交，状态跟随 .git 的变化更新，不再每隔几秒重读。
- 日志的文本筛选按回车生效并高亮匹配，文件历史保留合并提交，隐藏文件夹与 vendor 中的仓库不再被识别。
- 空间不足时，提交面板中的文件名与日志的筛选输入框仍保持可读。

## [0.1.4] - 2026-11-20

### English

- Update Project and Push no longer grey out while Revtrail fetches in the background, for instance on coming to the front: they run as soon as the fetch ends.
- The Git log window has a tool window's background, as GoLand's, so the lines between its branches, commits and details show.

### 简体中文

- 后台拉取（例如切回窗口时）期间，更新项目与推送不再置灰：点了之后会在拉取结束后立刻执行。
- Git 日志窗口改用工具窗口的背景色，与 GoLand 一致，分支、提交与详情之间的分割线清晰可见。

## [0.1.3] - 2026-11-18

### English

- Windows nobody can see on macOS, such as background project tabs, minimized or covered windows, give back most of the memory they drew with.

### 简体中文

- macOS 上看不见的窗口（后台项目标签、最小化或被遮住的窗口）会释放绘制占用的大部分内存。

## [0.1.2] - 2026-11-18

### English

- The title bar matches GoLand's on macOS: as tall, with the window buttons spaced and placed as GoLand's and the project and branch names at its size.

### 简体中文

- macOS 上标题栏与 GoLand 一致：高度相同，红绿灯的间距与位置、项目名与分支名的字号都和 GoLand 一样。

## [0.1.1] - 2026-11-18

### English

- Settings › AI shows the saved API key as its first and last characters with dots between, instead of an empty field.
- While Git fetches or runs an operation, the branch popup still opens repositories and branches; only its actions wait, shown greyed.

### 简体中文

- 设置 › AI 中已保存的 API Key 显示首尾字符、中间以圆点代替，不再是空白输入框。
- Git 拉取或执行操作期间，分支弹窗仍可进入仓库与分支，只有操作项暂时置灰。

## [0.1.0] - 2026-11-18

### English

- **Reading and navigation** — an IntelliJ-style project tree with file operations, tabs with pinning, preview tabs and splits, Search Everywhere, Recent Files and an inspection widget, on IntelliJ's macOS keymap.
- **Code intelligence and refactoring** — definitions, usages, hover and diagnostics, plus Rename, Extract, Inline, context actions, Optimize Imports and Reformat Code from gopls and tsrs.
- **Git** — IntelliJ's Git menu and log with branches and filters, interactive rebase, stash, worktrees, remotes, clone, Smart Checkout and several repositories in one folder.
- **Previews** — Markdown as GitHub renders it with synced scrolling, SVG and images, and colored file-type icons.
- **Look** — GoLand's New UI colors, icons and editor schemes, and a new app icon.
- **Fixes** — folders deleted outside Revtrail leave the tree, and Git errors are recognized in any language.

### 简体中文

- **阅读与导航** — IntelliJ 风格的项目树与文件操作，标签固定、预览标签与分屏，Search Everywhere、最近文件与检查小部件，键位沿用 IntelliJ 的 macOS 键位。
- **代码智能与重构** — 定义、用法、悬浮文档与诊断，以及来自 gopls 和 tsrs 的重命名、提取、内联、上下文操作、优化导入与重新格式化。
- **Git** — IntelliJ 的 Git 菜单与带分支、筛选的日志，交互式变基、储藏、工作树、远程仓库管理、克隆、Smart Checkout，并支持一个文件夹里的多个仓库。
- **预览** — 按 GitHub 方式渲染并同步滚动的 Markdown，SVG 与图片预览，彩色文件类型图标。
- **外观** — GoLand 新界面的配色、图标与编辑器配色方案，以及新的应用图标。
- **修复** — 在 Revtrail 之外删除的文件夹会从项目树消失；任何语言下的 Git 错误都能正确识别。
