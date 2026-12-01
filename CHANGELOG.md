# Changelog

User-facing changes, newest first. Each release has the same notes in English and Simplified Chinese.

## Unreleased

### English

- Fixed folderless windows crashing during Hex search, file comparison, and Bookmarks/Recent Locations previews, and prevented Quick Definition from crashing on unsaved lines.
- Fixed Find in Folder, Add to .gitignore, Toggle Inline Diff, Advanced Settings' Open Config button and Data Folder path, and restoring workspace settings when no tabs are open.
- File saves and `.gitignore` updates now write atomically while preserving symlinks and permissions, and closing a workspace or removing managed gopls cleans up previews and language servers reliably.
- Wired Notifications settings (terminal waiting/bell, task done/failed, sound, Dock badge and bounce) and Terminal settings (wheel/trackpad scroll speed and dimming unfocused panes).
- Improved frame rendering performance and memory bounds for the project tree, commands, Git log search, task output, avatars, and Markdown previews, and fixed CRLF refactoring, UTF-8 Go to Line columns, staged-rename discard, single-commit undo, and file rename bookmark migration.
- Enhanced Markdown reading and writing: interactive task checkboxes in preview, clickable workspace `file:line` / `#heading` code references and link context menus, pure-Go TeX/Typst math rendering, Markdown heading outline in File Structure (`Cmd+F12` and sidebar), status-bar word/CJK count, and source-mode writing helpers (list/quote continuation, list Tab indent/outdent, delimiter wrapping, and smart URL paste).

### 简体中文

- 修复未打开文件夹时十六进制查找、文件对比以及书签/最近位置预览触发崩溃的问题，并防止快速定义在未保存行上越界崩溃。
- 修复项目树右键「在文件夹中查找」「添加到 .gitignore」、切换内联差异（Toggle Inline Diff）、高级设置中的打开配置文件按钮与数据目录路径，以及无打开标签时工作区设置丢失的问题。
- 文件保存与 `.gitignore` 写入改为保留符号链接和权限的原子替换，并修复关闭工作区泄漏 HTML 预览以及移除托管 gopls 后 Go 语言服务无法恢复的问题。
- 补齐通知设置（终端等待/响铃、任务完成/失败、提示音、Dock 徽章与弹跳）与终端设置（滚轮/触控板滚动速度与失焦终端淡化）的完整实现。
- 优化项目树、命令表、Git 日志正则高亮、任务输出、头像与 Markdown 预览缓存的性能与内存上限，并修复 CRLF 重构、UTF-8 按字符跳转列、暂存重命名回滚、单提交撤销以及重命名迁移书签等边界问题。
- 增强 Markdown 读写体验：预览内直接勾选任务清单、行内代码 `file:line` / `#heading` 点击直达源码与链接右键菜单、纯 Go TeX/Typst 数学公式渲染、File Structure（`Cmd+F12` 与侧栏）标题大纲、状态栏词数/CJK 统计，以及源码写作辅助（列表与引用续行、Tab 缩进、选区符号包裹、粘贴 URL 成链）。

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
