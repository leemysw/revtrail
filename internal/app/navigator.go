// INPUT: 工作区目录、树选择与 git 状态。
// OUTPUT: 左侧导航栏、Project 标题与悬停显示的操作（含 ⋮ 与隐藏）、项目树（项目文件夹为根节点）、单击 / 双击 / 键盘打开、根节点菜单。
// POS: Project 工具窗口；文件管理逻辑在 tree_files.go。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// The tool window bar selects the navigator shown here.
func (a *App) navigatorPane() {
	pane := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Of().Sidebar))
	pane.Children(func() {
		on(a, func() int { return a.navigator }, func(n int) {
			switch n {
			case navGit:
				a.gitNavigator()
			case navStructure:
				a.structureNavigator()
			case navProblems:
				a.problemsNavigator()
			default:
				a.projectNavigator()
			}
		})
	})
}

func (a *App) projectNavigator() {
	// The tree's folder rows take drops before this root target.
	container := ui.Column().Style(s.Grow(1), s.Width(s.Fill))
	container.OnFileDrop(func(paths []string) { a.do(func() { a.copyInto(a.root, paths) })() })
	container.OnDrop(func(v *tabDrag, _ ui.Point) {
		if v.from == nil && v.change == nil {
			a.do(func() { a.copyInto(a.root, []string{v.path}) })()
		}
	})
	// The header's actions show while the pointer is over the tool window
	// or it has the keyboard, as IntelliJ's.
	hovered := ui.NewSignal(false)
	container.OnHover(hovered.Set)
	actions := func() bool {
		a.track()
		return hovered.Get() || a.tree.focused
	}
	container.Children(func() {
		a.treeHeading(actions)
		on(a, a.treeView, func(v treeView) {
			switch v {
			case treeListFailed:
				ui.Column().Style(s.Grow(1), s.Padding(8, 12), s.Gap(6)).Children(func() {
					ui.Text(a.text(func() string { return locales.MsgCouldNotListTheFiles() + describeErr(a.quick.err) })).Style(s.TextColor(theme.Of().Err), s.FontSize(widget.FontSize(12)))
					ui.Button(locales.Retry()).OnClick(a.do(a.retryFiles))
				})
			case treeListing:
				ui.Row().Style(s.Align(s.Stretch), s.Padding(8, 12), s.Gap(8)).Children(func() {
					ui.Spinner()
					ui.Text(locales.MsgListingFiles()).Style(s.TextColor(theme.Of().Muted))
				})
			case treeNoMatches:
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(locales.MsgNoResults()).Style(s.TextColor(theme.Of().Muted))
				})
			default:
				a.fileTree()
			}
		})
	})
}

// treeView is what the project view shows below its header.
type treeView int

const (
	treeRows treeView = iota
	treeListFailed
	treeListing
	treeNoMatches
)

func (a *App) treeView() treeView {
	switch {
	case !a.filtering():
		// The project's folder is the tree's root node, as IntelliJ's:
		// its row shows while the entries load, or why they did not.
		return treeRows
	case a.quick.err != nil:
		return treeListFailed
	case a.quick.files == nil:
		return treeListing
	case a.filter.matches == 0:
		return treeNoMatches
	}
	return treeRows
}

// treeHeading is the tool window's header, as IntelliJ's: its name, what
// the filter matches, and the actions on the tree while they show.
func (a *App) treeHeading(actions func() bool) {
	ui.Row().Style(s.Width(s.Fill), s.Height(editorTabBarHeight), s.Padding(0, 8, 0, sidebarInset+4), s.Gap(6), s.Align(s.Center)).Children(func() {
		searching := func() bool { return a.filter.focus || a.filter.query != "" || a.filter.field.Focused() }
		on(a, func() int {
			switch {
			case searching():
				return 1
			case a.filter.speed.active():
				return 2
			}
			return 0
		}, func(mode int) {
			switch mode {
			case 1:
				a.filterBar()
			case 2:
				a.treeSearchField()
			default:
				ui.Text(locales.NavigatorProject()).Style(s.FontWeight(s.Bold), s.FontSize(widget.FontSize(13)), s.SingleLine(true), s.Grow(1), s.Shrink(1))
			}
		})
		a.when(a.filtering, func() {
			ui.Text(a.text(func() string {
				if a.quick.files == nil {
					return "Filtering…"
				}
				return fmt.Sprintf("%d of %d", a.filter.matches, len(a.quick.files))
			})).Style(s.FontSize(widget.FontSize(11)), s.TextColor(theme.Of().Dim), s.SingleLine(true), s.Shrink(1))
		})
		ui.Show(func() bool { return actions() || searching() }, func() {
			ui.Row().Style(s.Gap(toolWindowActionGap), s.NoShrink(true), s.Align(s.Center)).Children(func() {
				toolWindowAction(glyph.LocateChange, commandLabel("Select in Project View"), commandLabel("Select in Project View"), 0, a.flag(func() bool { return a.activePath() == "" })).OnClick(a.do(a.selectActiveInProject))
				toolWindowAction(glyph.CollapseChanges, "Collapse All", "Collapse All", 0, a.flag(a.filtering)).OnClick(a.do(func() {
					a.tree.Open.Replace(a.root)
					a.reveal = ""
					a.chooseInTree(a.root)
				}))
				toolWindowAction(glyph.MoreVertical, locales.ToolOptions(), locales.ToolOptions(), 0, false).Menu(func(m *ui.Menu) {
					m.Item(locales.MsgNewFile()).OnClick(a.do(func() {
						a.beginEntry(a.entryTarget(), false)
					}))
					m.Item(locales.ProjectNewFolder()).OnClick(a.do(func() {
						a.beginEntry(a.entryTarget(), true)
					}))
					m.Separator()
					m.Item(locales.ProjectReload()).OnClick(a.do(a.refreshAll))
				})
				a.hideToolWindowAction()
			})
		})
	})
}

// hideToolWindowAction is the — ending a tool window's header.
func (a *App) hideToolWindowAction() {
	toolWindowAction(glyph.Hide, locales.ToolHide(), locales.ToolHide(), 0, false).OnClick(a.do(func() {
		a.sidebarOff = true
	}))
}

func (a *App) projectRootMenu(m *ui.Menu, services services) {
	root := a.root
	m.Submenu(locales.ProjectMenuNew(), func(sub *ui.Menu) {
		sub.Item(locales.MsgNewFile()).OnClick(a.do(func() {
			a.beginEntry(root, false)
		}))
		sub.Item(locales.ProjectNewFolder()).OnClick(a.do(func() {
			a.beginEntry(root, true)
		}))
	})
	m.Separator()
	m.Item(locales.Copy()).OnClick(a.do(func() {
		a.copyFiles([]string{root})
	}))
	a.copyReferenceMenu(m, []string{root})
	paths := clipboardFiles(services)
	m.Item(locales.MsgPaste()).Disabled(len(paths) == 0).OnClick(a.do(func() {
		a.pasteInto(root, paths)
	}))
	m.Separator()
	m.Item(locales.FindFilesTitle()).OnClick(a.do(func() {
		a.find.mode, a.find.editingScope = findProject, false
		a.openFindPopup()
	}))
	m.Submenu(locales.ProjectOpenIn(), func(sub *ui.Menu) {
		label := locales.ProjectFileManager()
		if runtime.GOOS == "darwin" {
			label = "Finder"
		}
		sub.Item(label).OnClick(a.do(func() {
			if err := mygo.Shell.OpenPath(root); err != nil {
				a.note(locales.MsgCouldNotOpen()+describeErr(err), true)
			}
		}))
		sub.Item(locales.Terminal()).OnClick(a.do(func() {
			a.newTerminalTab()
		}))
	})
	if a.git.root != "" {
		m.Submenu("Git", func(sub *ui.Menu) {
			sub.Item(locales.MsgCommit()).OnClick(a.do(func() {
				a.showCommitNavigator()
			}))
			sub.Item(locales.ToolGitLog()).OnClick(a.do(func() {
				a.showGitLogPanel()
			}))
		})
	}
	m.Separator()
	m.Item(locales.ProjectReload()).OnClick(a.do(func() {
		a.refreshAll()
	}))
}

const toolWindowActionGap = 1

// toolWindowAction is an action of a tool window's header: its icon, and
// a count beside it in the accent when there is one.
func toolWindowAction[D s.BoolValue](icon *ui.SVG, label, tip string, count int, disabled D) ui.Element {
	pal := theme.Of()
	tint := pal.Muted
	if count > 0 {
		tint = s.Palette.Accent
	}
	b := ui.ButtonBase().Key(label).Label(label).Tooltip(tip).KeepFocus().Disabled(disabled).Style(s.Height(24), s.MinWidth(24), s.Padding(0, 4), s.Gap(1), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
		s.TextColor(tint), s.Hover(s.Background(pal.Pill)), s.Pressed(s.Background(pal.Pill)), s.Disabled(s.Background(s.Transparent), s.TextColor(pal.Dim)))
	b.Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.NoShrink(true))
		if count > 0 {
			ui.Text(fmt.Sprint(count)).Style(s.SingleLine(true), s.FontSize(widget.FontSize(10)), s.FontWeight(s.Bold))
		}
	})
	return b
}

// Filter Files also searches descendants of unopened folders.
func (a *App) filterBar() {
	field := ui.SearchField(bind(a, &a.filter.query, nil))
	field.Key("workspace-filter").Style(s.Grow(1), s.Height(24)).Label("Filter Files").Ref(&a.filter.field)
	field.OnShortcut(0, ui.KeyDown, a.do(func() { a.filter.toList = true }))
	ui.Watch(func() bool { a.track(); return a.filter.focus }, func(focus, _ bool) {
		if focus {
			a.filter.focus = false
			field.Focus()
		}
	})
}

// retryFiles lists the workspace's files again after listing failed.
func (a *App) retryFiles() {
	a.quick.files, a.quick.err, a.quick.listing = nil, nil, false
	a.filter.forQuery = ""
	a.ensureFiles()
}

// sidebarInset is how far a source list's rows, and their selection,
// stand in from the sidebar's edges, as AppKit's on macOS 26 and later.
const sidebarInset = 10

// listThemed is a box for a list or tree whose chosen rows show in
// IntelliJ's selection colors: blue while it has the keyboard, gray when
// it has not.
func listThemed() ui.Element {
	c := ui.Current()
	outer := ui.NewMemo(c.Theme)
	_ = outer.Peek()
	var base, tinted *ui.Theme
	return ui.Themed(func() *ui.Theme {
		if t := outer.Get(); t != base {
			base = t
			copied := *t
			copied.Accent, copied.AccentText = theme.Of().ListSelection, theme.Of().Text
			copied.SurfacePressed = theme.Of().ListSelectionInactive
			tinted = &copied
		}
		return tinted
	}).Style(s.Background(s.Transparent))
}

// fileTree is the project view's tree: the project's folder, or the
// filter's matches.
func (a *App) fileTree() {
	themed := listThemed().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0))
	themed.Children(func() {
		roots := func() []string {
			a.track()
			return a.treeRoots()
		}
		tree := ui.Tree(roots, func(p string) string { return p }, a.children, a.treeItem).
			Expanded(a.tree.Open).SelectMany(a.tree.Sel).Select(a.tree.Cur).Indent(12).
			Style(s.Grow(1), s.Width(s.Fill), s.Padding(0, sidebarInset)).Label(locales.Files())
		a.tree.list = tree
		ui.Watch(tree.FocusWithin, func(in, was bool) {
			if in != was {
				a.tree.focused = in
				a.touch()
			}
		})
		ui.Watch(a.tree.Cur.Get, func(p, was string) {
			if p != was {
				a.touch()
			}
		})
		// Typing in the tree starts its speed search, as IntelliJ's.
		tree.ObserveInput(func(ev ui.InputEvent) {
			if a.renameEntry == nil && a.createEntry == nil && !a.filtering() && a.filter.speed.input(ev) {
				a.do(func() { a.selectTreeMatch(0) })()
			}
		})
		// Choose the row of the active document once it shows.
		ui.Watch(func() int {
			a.track()
			if a.reveal == "" {
				return -1
			}
			return slices.Index(a.treeItems(), a.reveal)
		}, func(i, _ int) {
			if i >= 0 {
				a.chooseInTree(a.reveal)
				a.reveal = ""
				tree.ScrollTo(i, s.Center)
			}
		})
		ui.Watch(func() bool { a.track(); return a.filter.toList }, func(focus, _ bool) {
			if focus {
				a.filter.toList = false
				tree.Focus()
			}
		})
		// As IntelliJ's project view: Enter, F4 and Cmd+Down open the item
		// chosen, Shift+F6 renames it, Delete moves it to the Trash.
		open := func(p string) {
			if isPlaceholder(p) {
				return
			}
			if a.isTreeDir(p) {
				a.toggleDir(p)
			} else {
				a.openFromTree(p)
			}
		}
		tree.OnActivate(func(p string) { a.do(func() { open(p) })() })
		chosen := func(act func(string)) func() {
			return a.do(func() {
				if p := a.tree.Cur.Peek(); p != "" && !isPlaceholder(p) && a.renameEntry == nil && a.createEntry == nil {
					act(p)
				}
			})
		}
		tree.OnShortcut(0, ui.KeyF4, chosen(open))
		tree.OnShortcut(ui.Cmd, ui.KeyDown, chosen(open))
		tree.OnShortcut(ui.Shift, ui.KeyF6, chosen(func(p string) {
			if p != a.root {
				a.beginRename(p)
			}
		}))
		a.treeShortcuts(tree.Element)
	})
}

// clickTreeFile is a single click on a file of the tree: it chooses the
// row, and opens the file in the preview tab or for good when the
// settings say so, keeping the keyboard in the tree, as IntelliJ's.
func (a *App) clickTreeFile(p string) {
	switch {
	case a.cfg.PreviewTab:
		a.previewOpen(p)
	case a.cfg.OpenSingleClick:
		a.openFromTree(p)
	default:
		return
	}
	a.focusEditor = nil
}

// The chosen row is already visible, so opening it need not reposition the tree.
func (a *App) openFromTree(path string) {
	a.userOpen(path)
	if a.focus.preview == a.focus.active {
		a.focus.preview = ""
	}
	a.chooseInTree(path)
	a.reveal = ""
}

// isTreeDir reports whether a row is a folder, in the tree or in a
// filter's tree.
func (a *App) isTreeDir(p string) bool {
	if a.filtering() {
		return a.filter.tree[p] != nil
	}
	if p == a.root {
		return true
	}
	e, ok := a.entry(p)
	return ok && e.Dir
}

func (a *App) toggleDir(p string) {
	a.tree.Open.Toggle(p)
}

// treeItem is the row of p in the tree.
func (a *App) treeItem(p string, r ui.TreeRow) {
	switch {
	case strings.HasSuffix(p, entrySuffix):
		a.when(func() bool { return a.createEntry != nil && p == a.createEntry.dir+entrySuffix }, a.entryPanel)
		return
	case strings.HasSuffix(p, loadingSuffix):
		ui.Text(locales.MsgLoading()).Style(s.TextColor(theme.Of().Muted), s.FontSize(widget.FontSize(12)))
		return
	case strings.HasSuffix(p, errorSuffix):
		dir := strings.TrimSuffix(p, errorSuffix)
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(a.text(func() string {
				msg := "Could not read this folder"
				if d := a.dirs[dir]; d != nil && d.err != nil {
					msg += ": " + describeErr(d.err)
				}
				return msg
			})).Style(s.TextColor(theme.Of().Err), s.FontSize(widget.FontSize(12)), s.SingleLine(true), s.Shrink(1))
			ui.Button(locales.Retry()).Style(s.Padding(0, 6)).OnClick(a.do(func() {
				a.retryDir(dir)
			}))
		})
		return
	}
	c := ui.Current()
	services := services{c}
	// Extend the hit area into the row's padding and the sidebar's inset,
	// to the sidebar's edge as AppKit's rows, keeping the disclosure arrow
	// as a separate target.
	row := ui.Row().Style(s.Grow(1), s.Align(s.Center), s.Gap(6), s.Margin(-4, 0), s.MarginEnd(-(8 + sidebarInset)), s.Padding(4, 0), s.MinWidth(0))
	over := ui.NewSignal(false)
	row.Style(s.When(over, s.Background(theme.Of().DropZone)))
	dir := p == a.root || a.isTreeDir(p)
	if dir {
		row.OnFileDrop(func(paths []string) { a.do(func() { a.copyInto(p, paths) })() })
		row.OnFileDragOver(over.Set)
		row.OnDrop(func(v *tabDrag, _ ui.Point) {
			if v.from == nil && v.change == nil {
				// A drag inside the project view moves, as IntelliJ's.
				a.do(func() { a.moveInto(p, a.treeTargets(v.path)) })()
			}
		})
		row.OnDragOver(func(v *tabDrag, in bool) { over.Set(in && v.from == nil && v.change == nil) })
	}
	if p == a.root {
		// The row of the project's folder: its name, and where it is in a
		// quieter color, as IntelliJ's root node. Its menu is the
		// project's, without Rename or Delete.
		row.TooltipTruncated()
		row.ContextMenu(func(m *ui.Menu) { a.projectRootMenu(m, services) })
		row.Children(func() {
			glyph.DrawFolder(16)
			ui.Text(filepath.Base(p)).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
			ui.Text(tildePath(p)).Style(s.TextColor(theme.Of().Muted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		})
		return
	}
	row.ContextMenu(func(m *ui.Menu) { a.treeMenu(m, p, a.isTreeDir(p), services) })
	row.Drag(&tabDrag{path: p})
	// A single click on a file opens it in the preview tab, or for good,
	// as the settings say, the keyboard staying in the tree.
	r.Element().OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 1 && ev.Mods&(ui.Cmd|ui.Shift) == 0 && !a.isTreeDir(p) {
			a.do(func() { a.clickTreeFile(p) })()
		}
	})
	row.Children(func() {
		if dir {
			glyph.DrawFolder(16)
		} else {
			glyph.File(filepath.Base(p), 16)
		}
		on(a, func() bool { return a.renameEntry != nil && a.renameEntry.path == p }, func(renaming bool) {
			if renaming {
				a.renameField(a.renameEntry)
				return
			}
			a.live(func() { a.treeItemLabel(p, dir) })
		})
	})
}

// treeItemLabel is the name of the row of p, in the color of its git
// status.
func (a *App) treeItemLabel(p string, dir bool) {
	e, _ := a.entry(p)
	name := e.Name
	if a.filtering() || name == "" {
		name = filepath.Base(p)
	}
	_, status := a.treeGitStatus(p)
	t := a.filter.speed.filename(name).Style(s.SingleLine(true), s.Shrink(1), s.MinWidth(0), s.Ellipsis("…"))
	if status == 'I' {
		t.Style(s.TextColor(theme.Of().Dim))
	} else if !dir && a.cfg.GitStatus && status != 0 {
		t.Style(s.TextColor(theme.Of().GitFileColor(status)))
	}
	if d := a.docs[p]; d != nil && d.gone {
		t.Style(s.Strikethrough(true))
	}
	if e.Link {
		t.Style(s.Italic(true))
		glyph.Draw(glyph.Link, 11, theme.Of().Dim)
	}
}
