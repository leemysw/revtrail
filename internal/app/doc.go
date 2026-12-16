// Package app 是 Revtrail 的应用层：持有全部界面状态（*App），用 MyGo 1.0 保留式 UI 构建一次界面、经状态版本信号按需重建区域，并把下层各包装配成一个 IntelliJ 风格的阅读器 / 编辑器。
//
// L2 | 父级: internal（L1 见 AGENTS.md）
//
// 成员清单（按领域）：
//
// 装配与窗口：
//   - main.go：Main：建窗口、多项目窗口管理、菜单栏、Dock 与系统事件接入。
//   - app.go：App 状态本体（文档、编辑器组、树、语言服务器槽位）及打开 / 关闭工作区、建编辑器等核心操作。
//   - view.go：view：窗口界面的总构建、全局快捷键分派与编辑器按键绑定。
//   - bridge.go：App 普通字段与 1.0 信号之间的桥：touch / do / sync / track，按状态重建的区域 live / on / when，绑定 text / flag / bind / bindFunc，窗口服务 services。
//   - window_host.go：windowHost：实现 platform.Desktop（标题、对话框、废纸篓、剪贴板、窗口）。
//   - windows.go：两个窗口的显示同步与重新打开。
//   - project_manager.go：projectWindow 与退出前逐窗口确认未保存文件。
//   - project_session.go：记住 / 恢复上次打开的项目窗口。
//   - project_tabs_darwin.go：项目窗口标签栏集成与红绿灯定位（原生 AppKit 调用经 internal/platform）。
//   - project_tabs_other.go：项目标签与红绿灯位置相关函数的空实现。
//   - welcome.go：欢迎窗口：介绍、操作与最近项目列表。
//   - pprof.go：REVTRAIL_PPROF 设了本机地址时开启 pprof，供开发时分析内存。
//   - cli.go：openCLIPath / revealCLIPath：打开文件夹或在已打开的窗口中定位文件。
//
// 命令、按键与菜单：
//   - commands.go：commands() 命令表、commandNames、命令面板入口与 shell 命令安装。
//   - command_locale.go：commandLabel：命令的本地化标签。
//   - keymap.go：IntelliJ 按键表（mac / pc）、命令别名、编辑器绑定与 Copy Path / Copy Path From Content Root 等小操作。
//   - menubar.go：菜单栏的 View / Navigate / Code / Refactor / Git 菜单；Git 菜单按 IntelliJ 的顺序与子菜单（Patch、Uncommitted Changes、Current File），进行中的操作项只在有操作时出现。
//   - projects.go：File 菜单与 Dock 最近项目菜单。
//   - editor_menu.go：编辑器右键菜单中 App 追加的部分（Show Context Actions、Find Usages、Refactor、Go To、Copy Path/Reference、Compare with Clipboard、Open In、Git）。
//
// 编辑器与标签：
//   - editor_area.go：编辑区布局、分屏放置区、源码视图、行号栏分隔线、改动条与其弹窗与检查小部件。
//   - groups.go：编辑器组、标签增删、激活、固定、预览标签与最近文件记录。
//   - group_actions.go：在编辑器组间循环焦点、把标签移到下一组。
//   - tabbar.go：标签栏：标签样式、中键关闭、固定图标与右侧操作（Markdown 三种布局与 ⋮ 菜单）。
//   - tab_actions.go：批量关闭（其他 / 左侧 / 右侧 / 未修改 / 全部 / 未固定）、固定与标签右键菜单。
//   - editing.go：新建 / 打开文件、草稿缓存、未保存确认、保存与另存为。
//   - autosave.go：失焦保存、空闲定时保存、关闭前先保存再放行（guardClose）。
//   - recovery.go：崩溃恢复记录的读写。
//   - session.go：保存 / 恢复标签、分屏、diff 标签、固定状态与书签。
//   - hover.go：IntelliJ Quick Documentation 式的悬浮文档、定义预览、Cmd 悬停链接，以及光标处的 Quick Definition 与 Parameter Info。
//   - usages.go：IntelliJ 的 Show Usages 弹窗（光标处的紧凑列表，点外面或 Esc 关闭）与底部 Find 工具窗口（按文件分组的结果树 + 代码预览）。
//   - places.go：书签（F3 / Cmd+F3）、Recent Locations、Last Edit Location 与编辑位置的记录。
//   - refactor.go：语言服务器完成的重构与代码操作（Rename、Refactor This、Extract Variable / Method、Inline、Show Context Actions、Optimize Imports、Reformat Code），WorkspaceEdit 落到缓冲与磁盘，代码操作弹窗。
//   - markdown.go：Markdown / SVG / HTML 预览模式切换（Cmd+I）及 internal/mdview 与 *App 的桥接。
//   - html_preview.go：HTML 文件在网页视图里的预览、荧光笔划线工具栏/右键菜单、DOM 高亮同步、批注侧栏与选词翻译，保存后重新载入。
//   - image_preview.go：图片预览、复制图片与 SVG 预览。
//   - pdf_preview.go：PDF 文件的原生阅读与荧光笔批注视图（macOS 经 internal/pdfui），其他平台回退网页视图或降级界面。
//   - translate.go：复用现有 AI provider 的流式选词翻译弹窗（支持切换目标语言、复制译文与一键存为批注）及编辑器选区翻译入口。
//   - hex_preview.go：十六进制视图（internal/hexui）与 *App 的桥接。
//   - links.go：相对项目根的路径、代码引用、托管平台的文件 / 提交链接。
//
// 项目树与文件管理：
//   - navigator.go：左侧导航栏、Project 标题与悬停操作、以项目文件夹为根节点的项目树、单击 / 双击 / 键盘打开、根节点菜单。
//   - tree_files.go：多选、剪贴、粘贴移动、Copy / Move 对话框、比较文件、Git 子菜单、项目树右键菜单与按键（⌫ 删除、Alt+Shift+Cmd+C 复制相对路径，含 Finder 的 Cmd+C / Alt+Cmd+C）。
//   - file_actions.go：新建文件 / 文件夹输入框、移到废纸篓、拖入文件的复制。
//   - rename.go：重命名输入框、提交重命名并迁移标签、历史与固定状态。
//   - tree_search.go：项目树中直接键入的快速定位。
//   - treefilter.go：项目树筛选状态与同步。
//   - watch.go：工作区监听、事件应用与树的 git 状态。
//   - tool_window_bar.go：左侧与右侧工具窗口条（右侧常驻，顶部是 Notifications）、导航切换，终端按钮的 Move To 右键菜单与在两侧条之间拖动。
//
// 搜索与导航：
//   - find.go：Find in Files 的运行与 Search Everywhere 的状态、排序（rankQuick）与选择（chooseQuick）。
//   - quickopen.go：Search Everywhere 弹窗：标签（All / Files / Symbols / Actions / Text）、输入框与结果行。
//   - recent_files.go：Recent Files 弹窗（Cmd+E）：左列工具窗口、右列最近文件，Show edited only，输入即筛选，底部路径，Backspace 移除。
//   - find_popup.go：Find in Files 弹窗的结果列表、摘要与所选结果所在文件的只读预览。
//   - find_scope.go：查找范围栏（项目 / 模块 / 目录 / 自定义范围）与目录选择。
//   - file_symbols.go：File Structure（@ 查询）的符号拉取、过滤与结构导航栏。
//   - lsp_nav.go：语言服务器路由 / 重启、Go to Definition（在声明处改为查找用法）/ Implementation / Type Declaration、Find Usages / Callers（结果进 Find 工具窗口，Show Usages 与在声明处跳转时进弹窗）与结果代码的读取。
//   - problems.go：Problems 工具窗口的列表与跳转。
//   - diagnostics.go：诊断落到文档、F2 / F8 在当前文件的问题间跳转。
//
// Git：
//   - git.go：gitState、仓库选择、刷新、基准版本、改动 diff 标签与提交流程。
//   - git_actions.go：分支操作菜单与后台 git 任务（runBranchJob / runSmartJob）。
//   - branches.go：分支选择器（本地 / 远程 / 标签、按仓库分组）与切换、新建入口。
//   - remote.go：同步、Update Project、拉取后的通知与跳转到日志。
//   - push.go：Push 对话框：仓库行、目标分支编辑、待推提交与文件 diff。
//   - commit_inclusion.go：提交纳入勾选框、计数与右键菜单。
//   - commit_message.go：生成 / 历史提交信息等操作。
//   - commit_options.go：Commit 工具窗口标题行（Commit / Stash 标签）、提交工具栏（含显示差异、储藏）与选项弹出按钮。
//   - git_change_tree.go：改动树（按目录 / 分组）的行、选择与快捷键。
//   - git_change_delete.go：删除改动文件、可撤销的删除与恢复。
//   - diff_blocks.go：工作区 diff 视图的块勾选、块回滚确认、diff 布局切换与变更块跳转。
//   - git_dialogs.go：通用模态框、confirmAction 确认对话框、gitPrompt 输入框、本地改动冲突时的 Smart / Force Checkout 选择。
//   - git_inspect.go：Annotate、文件历史窗口、Compare with Branch、补丁复制 / 应用。
//   - git_log_window.go：底部 Git 工具窗口（独立于 Terminal 显示隐藏）：标题行（Log / Worktrees 标签、+、标签列表、⋮、隐藏）；日志的工具栏（文本、分支、用户、日期、路径筛选，IntelliSort，刷新、拣选、视图选项、转到哈希）、提交列表与详情（工具栏 + 按目录的文件树）。
//   - git_log_branches.go：日志的分支面板：竖排操作条与按目录分组的引用树（收藏、我的分支、定位到日志）。
//   - git_worktrees.go：Git 工具窗口的 Worktrees 标签页：工作树的列出、新建、打开与删除。
//   - git_remotes.go：Git 菜单里 IntelliJ 独有入口的操作：Manage Remotes 对话框、Clone 对话框、Merge… / Rebase…、当前文件的 Add / Show Diff / Rollback、从剪贴板应用补丁。
//   - gitlog.go：日志表格的列定义与行绘制（无表头、24pt 行、圆角选中、合并提交置灰；分支 / 标签以标签图标靠右显示在提交信息列内）。
//   - history.go：提交标签页（文件列表、统计、信息）与图谱泳道绘制。
//   - git_rebase.go：交互式变基对话框、Drop / Reword / Fixup 操作。
//   - git_stash.go：Stash Changes、Unstash 窗口、Stash 标签页与储藏操作。
//   - merge.go：三方合并冲突编辑器（internal/mergeui）与 *App 的桥接。
//   - avatars.go：作者头像的异步加载、缓存与绘制。
//
// 终端、任务与工具：
//   - terminal.go：终端面板（编辑器底色）、标签与启动；终端链接（路径、file:// 超链接、vscode://file 等编辑器 URL）在 Revtrail 中打开；Terminal 工具窗口 Move To 底部 / 右侧，编辑区与右侧（Notifications 在上、Terminal 在下）、底部工具窗口（Terminal、Git 或 Find）的分栏。
//   - terminal_header.go：终端各标签组的标签条（左上那组带标题、右上那组带工具窗口操作）：配置切换、SSH 连接对话框。
//   - terminal_groups.go：终端的标签组，对齐 IntelliJ 的终端分屏：Split Right / Split Down 新开一组，标签拖到组边分出新组、拖到中间并入，拖动时标出落点。
//   - terminal_find.go：终端查找条（Cmd+F）：高亮匹配、计数、上下切换、Esc 关闭。
//   - terminal_selection.go：终端的启动环境，把当前选区同步给终端里的 AI 代理。
//   - terminal_env.go：终端在项目的 Go / Python 环境里启动（GOROOT、GOPATH、模块变量，激活 virtualenv / conda）。
//   - external_terminal.go：在系统终端（Terminal / iTerm 等）中打开目录。
//   - tasks.go：Go 构建 / 测试任务的运行、停止与输出视图。
//   - notifications.go：桌面通知、提示音、Dock 徽章与弹跳。
//   - notification_center.go：应用内通知：Git 等操作的结果与错误记入右侧 Notifications 工具窗口，未打开时弹出气泡（信息 10 秒后消失、错误常驻）并在铃铛上标未读。
//   - log_panel.go：底部 Output 面板的日志视图。
//   - tools.go：findRipgrep / findGopls / findTy 与设置里安装、移除托管工具的后台任务；安装本身在 internal/tools。
//   - install.go：安装 / 移除 Revtrail 自己托管的 tsrs。
//
// 设置与外观：
//   - settings.go：设置窗口框架、侧栏导航、通用设置卡片与偏好同步。
//   - settings_general.go：设置窗口的外观（含四套内置配色主题预览卡片）、通用、编辑器、通知与终端面板。
//   - settings_tools.go：设置窗口的代码智能、搜索、版本控制、快捷键、高级与关于面板。
//   - settings_python.go：设置窗口的 Python 解释器面板（按项目选择、添加、新建 .venv、已装的包），给 ty 的解释器与给终端的激活变量。
//   - settings_go.go：设置窗口的 Go 面板（GOROOT、GOPATH、Go Modules 环境变量）与 goEnv：gopls 与 Go 任务的 Go 环境。
//   - ai_settings.go：设置 › AI 面板与模型列表拉取。
//   - font_settings.go：字体选择弹窗与预览。
//   - theme.go：(*App).colors、明暗外观与配色主题预设切换及界面 / 编辑器 / 终端主题联动；通用控件在 internal/widget。
//   - toolbar.go：顶部工具栏（项目徽标、设置）、状态栏（路径、光标、行分隔符、编码、缩进）、项目选择器与活动指示。
//   - *_test.go：行为测试（58 个文件）；harness_test.go 是界面测试夹具。
//
// [PROTOCOL]: 变更时更新此头部，然后检查 AGENTS.md
package app
