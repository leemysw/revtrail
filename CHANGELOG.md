# Changelog

User-facing changes, newest first. Each release has the same notes in English and Simplified Chinese.

## Unreleased

### English

- Find in Files previews the chosen result as IntelliJ IDEA does: the whole file, highlighted and read-only, at the matching line with the matches marked, following the choice as you move through the results. Each result shows its file name and line, with the path in the tooltip. The commit tree no longer repeats a file's status as a letter; the color of its name shows it, as in IntelliJ IDEA.
- Recent Files (`Cmd+E`) is IntelliJ's popup again rather than a mode of Search Everywhere: the tool windows on the left with their keys, the recent files on the right with the file shown before chosen, and the chosen file's path at the bottom. Press `Cmd+E` again for Recently Edited Files (Show edited only), type to filter both columns, use Left / Right to switch between them, and press Backspace to drop a file from the list.
- Settings has a Python Interpreter pane, as PyCharm's, chosen per project: Automatic uses the project's `.venv`, or choose any interpreter found on the machine (virtualenv, conda, pyenv, uv, Poetry, Homebrew…) or add one by its folder. ty resolves third-party imports in the chosen environment, new terminals start with it activated after the shell's startup files (so a `.zshrc` that sets PATH cannot undo it, and the prompt shows the environment), the pane lists its packages, and a project without an environment can create a `.venv`. Installing packages or creating a `.venv` in the terminal is picked up: ty restarts and the package list refreshes.
- Settings has a Go pane, as GoLand's: choose the GOROOT from the Go SDKs found on the machine or add one by its folder, and set GOPATH and variables such as GOPROXY, GOPRIVATE or GOFLAGS. gopls, Go build / test, the managed gopls install and new terminals run with this environment, and gopls restarts when it changes.
- The Markdown preview draws Mermaid diagrams (flowcharts, sequence, state and class diagrams) and Graphviz DOT diagrams instead of showing their code, in Mermaid's colors for the light and dark appearance, shrunk to fit the preview's width. A diagram that cannot be drawn shows its code with the reason.
- Hover documentation looks like IntelliJ's Quick Documentation: the declaration as highlighted code, then the text, then a table such as Package path and Module. Doc comments with a `[Name]: text` line no longer turn the rest of the popup into raw code.
- In the project view, Backspace now deletes the chosen files after asking, as in IntelliJ IDEA. `Alt+Shift+Cmd+C` (`Ctrl+Alt+Shift+C` on Windows and Linux) copies the relative path of the chosen files, or of the open file in the editor.
- Find in the terminal: `Cmd+F` (`Ctrl+F` on Windows and Linux) opens a find bar that highlights matches in the output and scrollback and shows their count. Enter and Shift+Enter step through the matches, and Escape closes the bar.
- The Terminal splits as in IntelliJ IDEA: each split is a group of tabs with its own tab bar. Split Right / Split Down (`Cmd+D` / `Cmd+Shift+D`) open a terminal beside the current one, and dragging a tab to the edge of a group splits it off there, while dropping it on a group's middle or tab bar moves it into that group. Dragging a tab or the Terminal's stripe button now shows where it will land, as IntelliJ does.
- The popup of a Git change marker matches IntelliJ's. It opens under the changed lines with a small toolbar (Previous / Next Change, Rollback, Show Diff, Copy), and the old lines line up with the editor's text. Clicking elsewhere closes it, and Show Diff opens the file's diff.
- Moved to MyGo 1.0's retained UI: the window now redraws only what changed instead of the whole view every frame, so it uses less CPU and stays responsive with large projects. The editor's "thicker text" option is gone, since the new editor has no such setting (the terminal's stays). Typing the first letter of a speed search in the project view no longer goes through the input method.

### 简体中文

- Find in Files 的预览与 IntelliJ IDEA 一致：显示所选结果所在的整个文件（带语法高亮、只读），定位到命中行并标出匹配，随结果的选择切换。每条结果显示文件名和行号，完整路径在悬停提示里。提交树不再用字母重复显示文件状态，与 IntelliJ IDEA 一样只用文件名的颜色表示。
- 最近的文件（`Cmd+E`）恢复为 IntelliJ 的独立弹窗，不再是 Search Everywhere 的一个模式：左列是工具窗口及其快捷键，右列是最近的文件并默认选中上一个文件，底部显示所选文件的路径。再按 `Cmd+E` 切换为“最近编辑的文件”（仅显示已编辑），直接输入即可筛选两列，左右方向键在两列间切换，Backspace 把文件从列表中移除。
- 设置新增 Python 解释器面板，与 PyCharm 一致，按项目选择：“自动”使用项目的 `.venv`，也可以从本机找到的解释器（virtualenv、conda、pyenv、uv、Poetry、Homebrew 等）中选，或按文件夹添加。ty 在所选环境里解析第三方库，新开的终端在 shell 启动文件之后激活它（`.zshrc` 改 PATH 也不会覆盖，提示符显示环境名），面板列出已装的包；项目没有环境时可一键新建 `.venv`。在终端里装包或新建 `.venv` 会被自动发现：ty 重启，包列表刷新。
- 设置新增 Go 面板，与 GoLand 一致：从本机找到的 Go SDK 中选择 GOROOT，或按文件夹添加，并可设置 GOPATH 以及 GOPROXY、GOPRIVATE、GOFLAGS 等变量。gopls、Go 构建 / 测试、托管安装 gopls 以及新开的终端都在这套环境里运行，修改后 gopls 自动重启。
- Markdown 预览会把 Mermaid 图（流程图、时序图、状态图、类图）和 Graphviz DOT 图直接画出来，不再显示代码；明暗主题下沿用 Mermaid 的配色，图比预览宽时自动缩小。画不出的图显示源码和原因。
- 悬浮文档改为 IntelliJ Quick Documentation 的样式：先是高亮的声明代码，然后是正文，最后是 Package path、Module 等信息表。文档注释里有 `[Name]: 文字` 这样的行时，弹窗的后半部分不再变成原始代码。
- 项目树中按 Backspace（⌫）会在确认后删除选中的文件，与 IntelliJ IDEA 一致。`Alt+Shift+Cmd+C`（Windows / Linux 上为 `Ctrl+Alt+Shift+C`）复制选中文件的相对路径；在编辑器中复制当前文件的相对路径。
- 终端支持查找：`Cmd+F`（Windows / Linux 上为 `Ctrl+F`）打开查找条，在输出和回滚记录中高亮匹配项并显示数量。Enter / Shift+Enter 在匹配项间切换，Esc 关闭。
- 终端分屏与 IntelliJ IDEA 一致：每块分屏是一组标签，各有自己的标签条。Split Right / Split Down（`Cmd+D` / `Cmd+Shift+D`）在旁边新开终端；把标签拖到某组的边缘即在那一侧分出新组，拖到组中间或标签条上则并入该组。拖动终端标签或终端的工具条按钮时，会像 IntelliJ 一样标出将要落下的位置。
- Git 改动标记的弹窗与 IntelliJ 一致：在改动行下方弹出，带一条小工具条（上一个 / 下一个更改、回退、显示差异、复制），原有行与编辑器正文对齐。点击别处即关闭，“显示差异”会打开该文件的 diff。
- 界面迁移到 MyGo 1.0 的保留式 UI：窗口只重绘变化的部分，不再每帧重绘整个界面，CPU 占用更低，大项目中也更流畅。新编辑器没有“加粗文字”选项，因此移除了编辑器的该设置（终端的保留）。在项目树中输入速搜的首个字母不再经过输入法。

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
