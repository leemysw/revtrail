// INPUT: a.recent（最近显示的文件）、a.edits（编辑过的位置）、工具窗口的显示函数与命令键位。
// OUTPUT: Recent Files 弹窗（Cmd+E）：左列工具窗口、右列最近文件，Show edited only（再按 Cmd+E 切换），输入即筛选，底部显示所选文件的路径，Backspace 从列表移除。
// POS: IntelliJ 的 Recent Files / Recently Edited Files 弹窗。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/search"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

// recentPopup is the state of Recent Files.
type recentPopup struct {
	open   bool
	edited bool   // Recently Edited Files: only the files edited
	query  string // the speed search's text
	col    int    // the column with the keyboard: recentTools or recentFiles
	sel    [2]int // the row chosen in each column
	ranked string // the query and mode the rows were ranked for

	tools []int           // indices into recentToolWindows(), as filtered
	files []search.Scored // workspace-relative paths, as filtered

	toolList *ui.ListElement[recentItem, string]
	fileList *ui.ListElement[recentItem, string]
}

// The columns of Recent Files.
const (
	recentTools = iota
	recentFiles
)

// recentItem is a row of a column of Recent Files: its index and what
// it shows, as its key.
type recentItem struct {
	i   int
	key string
}

// recentToolWindow is a tool window Recent Files lists on its left.
type recentToolWindow struct {
	label   func() string
	icon    *ui.SVG
	command string // the command whose keys the row shows, if any
	show    func(a *App)
}

// recentToolWindows are the tool windows, in the stripes' order.
func recentToolWindows() []recentToolWindow {
	return []recentToolWindow{
		{locales.NavigatorProject, glyph.WelcomeFolder, "Show or Hide the Navigator", func(a *App) { a.showNavigator(navFiles) }},
		{locales.MsgCommit, glyph.CommitToolWindow, "Show Git", func(a *App) { a.showNavigator(navGit) }},
		{locales.ToolStructure, glyph.Lines, "", func(a *App) { a.showNavigator(navStructure) }},
		{locales.ProblemsList, glyph.ErrorMark, "Show Problems", func(a *App) { a.showNavigator(navProblems) }},
		{locales.ToolGitLog, glyph.Git, "Git: Show Log", func(a *App) { a.showGitLogPanel() }},
		{locales.Terminal, glyph.Prompt, "Show or Hide the Terminal", func(a *App) { a.showTerminal() }},
		{locales.Notifications, glyph.Bell, "", func(a *App) {
			if !a.notices.open {
				a.toggleNotifications()
			}
		}},
	}
}

// showNavigator shows navigator mode in the sidebar, as choosing its
// tool window does: shown already, it stays.
func (a *App) showNavigator(mode int) {
	if a.sidebarOff || a.term.maximized != noToolWin || a.navigator != mode {
		a.toggleNavigator(mode)
	}
}

// openRecentFiles is IntelliJ's Recent Files (Cmd+E): the tool windows
// and the workspace's files shown lately, the latest first, the one
// shown now at the top and the one before chosen. Pressed again it
// shows only the files edited, as Show edited only.
func (a *App) openRecentFiles() {
	a.quick.open, a.find.open = false, false
	a.recentPop = recentPopup{open: true, col: recentFiles, ranked: "\x00"}
	a.rankRecent()
}

// toggleRecentEdited is Cmd+E in Recent Files: Show edited only.
func (a *App) toggleRecentEdited() {
	a.recentPop.edited = !a.recentPop.edited
}

// recentPaths lists Recent Files' paths relative to the workspace, the
// latest first.
func (a *App) recentPaths() []string {
	var out []string
	for _, p := range slices.Backward(a.recent) {
		if a.root != "" && workspace.Within(a.root, p) {
			out = append(out, filepath.ToSlash(workspace.RelPath(a.root, p)))
		}
	}
	return out
}

// editedPaths lists the workspace's files edited lately, relative to
// it, the latest first, for Recently Edited Files.
func (a *App) editedPaths() []string {
	var out []string
	for _, e := range slices.Backward(a.edits.List) {
		if a.root == "" || !workspace.Within(a.root, e.Path) {
			continue
		}
		if rel := filepath.ToSlash(workspace.RelPath(a.root, e.Path)); !slices.Contains(out, rel) {
			out = append(out, rel)
		}
	}
	return out
}

// rankRecent filters the columns by the speed search, and chooses the
// file before the one shown when the list is new, as IntelliJ's.
func (a *App) rankRecent() {
	r := &a.recentPop
	query := strings.TrimSpace(r.query)
	key := fmt.Sprint(r.edited, "\x00", query)
	paths := a.recentPaths()
	if r.edited {
		paths = a.editedPaths()
	}
	r.files = search.Files(paths, query, maxRecentFiles)
	r.tools = r.tools[:0]
	for i, t := range recentToolWindows() {
		if query == "" || len(search.Fuzzy([]string{t.label()}, query, 1)) > 0 {
			r.tools = append(r.tools, i)
		}
	}
	if key != r.ranked {
		r.ranked = key
		r.sel = [2]int{}
		if query == "" && !r.edited && len(r.files) > 1 {
			r.sel[recentFiles] = 1
		}
		if len(r.files) == 0 && len(r.tools) > 0 {
			r.col = recentTools
		} else if len(r.tools) == 0 && len(r.files) > 0 {
			r.col = recentFiles
		}
	}
	r.sel[recentTools] = clampIndex(r.sel[recentTools], len(r.tools))
	r.sel[recentFiles] = clampIndex(r.sel[recentFiles], len(r.files))
}

func clampIndex(i, n int) int { return max(0, min(i, n-1)) }

// recentLen is the number of rows of column col.
func (r *recentPopup) recentLen(col int) int {
	if col == recentTools {
		return len(r.tools)
	}
	return len(r.files)
}

// moveRecent moves the choice in the column with the keyboard by step.
func (a *App) moveRecent(step int) {
	r := &a.recentPop
	n := r.recentLen(r.col)
	if n == 0 {
		return
	}
	r.sel[r.col] = (r.sel[r.col] + step + n) % n
	list := r.fileList
	if r.col == recentTools {
		list = r.toolList
	}
	if list != nil {
		list.ScrollTo(r.sel[r.col], style.Center)
	}
}

// switchRecentColumn gives the keyboard to the other column, if it has
// rows: Left and Right.
func (a *App) switchRecentColumn(col int) {
	if a.recentPop.recentLen(col) > 0 {
		a.recentPop.col = col
	}
}

// chooseRecent opens the row chosen in column col.
func (a *App) chooseRecent(col, i int) {
	r := &a.recentPop
	if i < 0 || i >= r.recentLen(col) {
		return
	}
	r.open = false
	if col == recentTools {
		recentToolWindows()[r.tools[i]].show(a)
		return
	}
	a.userOpen(joinRoot(a.root, r.files[i].Path))
}

// forgetRecent takes the chosen file out of the list: Backspace or
// Delete, as IntelliJ's.
func (a *App) forgetRecent() {
	r := &a.recentPop
	if r.col != recentFiles || len(r.files) == 0 {
		return
	}
	p := joinRoot(a.root, r.files[r.sel[recentFiles]].Path)
	a.recent = slices.DeleteFunc(a.recent, func(q string) bool { return q == p })
	if r.edited {
		a.edits.Forget(p)
		a.editBack = min(a.editBack, len(a.edits.List))
	}
	a.rankRecent()
	a.saveConfigSoon()
}

// recentTitle is the popup's title, which tells its mode.
func (a *App) recentTitle() string {
	if a.recentPop.edited {
		return locales.RecentEditedFiles()
	}
	return locales.RecentFilesTitle()
}

// recentFooter is the path of the file chosen, the home folder as ~.
func (a *App) recentFooter() string {
	r := &a.recentPop
	if r.col != recentFiles || len(r.files) == 0 {
		return ""
	}
	p := joinRoot(a.root, r.files[r.sel[recentFiles]].Path)
	if home, err := os.UserHomeDir(); err == nil && workspace.Within(home, p) {
		return "~" + string(filepath.Separator) + workspace.RelPath(home, p)
	}
	return p
}

// recentFilesPopup draws Recent Files.
func (a *App) recentFilesPopup() {
	r := &a.recentPop
	c := ui.Current()
	size := c.Size()
	open := bindFunc(a, func() bool { return true }, func(v bool) {
		if !v {
			r.open = false
		}
	})
	ui.DialogBase(open, func(back, panel ui.Element) {
		panel.OverlayShortcut(ui.Cmd, ui.KeyE, a.do(a.toggleRecentEdited))
		back.Style(style.Background(theme.Shade(.16)))
		pal := theme.Of()
		panel.Style(style.Width(func() float32 { return min(720, size.Get().Width-32) }), style.Height(func() float32 { return min(460, size.Get().Height-48) }),
			style.Radius(8), style.Background(pal.Popover), style.BorderWidth(1), style.BorderColor(pal.PopoverEdge),
			style.Shadow(style.BoxShadow{Y: 10, Blur: 28, Color: theme.Shade(.3)}))
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill)).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Padding(8, 12), style.Gap(10), style.Align(style.Center)).Children(func() {
				ui.Text(a.text(a.recentTitle)).Style(style.FontWeight(600), style.SingleLine(true))
				in := ui.TextInput(bind(a, &r.query, nil))
				in.OnSubmit(a.do(func() { a.chooseRecent(r.col, r.sel[r.col]) }))
				in.OnTextKey(func(k ui.TextKey) bool {
					var fn func()
					switch {
					case k.Mods == 0 && k.Key == ui.KeyEscape:
						fn = func() { r.open = false }
					case k.Mods == 0 && k.Key == ui.KeyDown:
						fn = func() { a.moveRecent(1) }
					case k.Mods == 0 && k.Key == ui.KeyUp:
						fn = func() { a.moveRecent(-1) }
					case k.Mods == 0 && k.Key == ui.KeyLeft && r.query == "":
						fn = func() { a.switchRecentColumn(recentTools) }
					case k.Mods == 0 && k.Key == ui.KeyRight && r.query == "":
						fn = func() { a.switchRecentColumn(recentFiles) }
					case k.Mods == 0 && (k.Key == ui.KeyBackspace || k.Key == ui.KeyDelete) && r.query == "":
						fn = a.forgetRecent
					default:
						return false
					}
					a.do(fn)()
					return true
				})
				in.Label(locales.Search()).Style(style.Grow(1), style.Background(style.Transparent), style.BorderWidth(0), style.TextColor(pal.Text)).AutoFocus()
				ui.Checkbox(bindFunc(a, func() bool { return r.edited }, func(v bool) { r.edited = v }), locales.RecentEditedOnly()+"  "+widget.KeyLabel("Cmd+", "E")).KeepFocus()
			})
			ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(pal.Separator))
			ui.Row().Style(style.Width(style.Fill), style.Grow(1), style.Shrink(1), style.Align(style.Stretch)).Children(func() {
				ui.Column().Style(style.Width(200), style.Padding(6), style.Background(pal.Sidebar)).Children(func() {
					a.recentToolColumn()
				})
				ui.Box().Style(style.Width(1), style.Background(pal.Separator))
				ui.Column().Style(style.Grow(1), style.Shrink(1), style.Padding(6)).Children(func() {
					a.recentFileColumn()
				})
			})
			ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(pal.Separator))
			ui.Text(a.text(a.recentFooter)).Style(style.Padding(6, 12), style.FontSize(widget.FontSize(11)), style.TextColor(pal.Muted), style.SingleLine(true), style.Height(26))
		})
	})
}

// recentPopupRow is a row of column col with the look of its choice: the accent when
// its column has the keyboard, the selected row's gray otherwise.
func (a *App) recentPopupRow(col, i int, key string) ui.Element {
	r := &a.recentPop
	row := ui.Row().Key(key).Style(style.Width(style.Fill), style.Padding(4, 8), style.Gap(8), style.Align(style.Center), style.Radius(4))
	if r.sel[col] == i {
		if r.col == col {
			row.Style(style.Background(style.Palette.Accent))
		} else {
			row.Style(style.Background(theme.Of().SelectedRow))
		}
	}
	row.OnClick(a.do(func() { a.chooseRecent(col, i) }))
	return row
}

func (a *App) recentToolColumn() {
	r := &a.recentPop
	items := ui.NewMemoFunc(func() []recentItem {
		a.track()
		out := make([]recentItem, len(r.tools))
		for i, t := range r.tools {
			out[i] = recentItem{i, fmt.Sprint(t, r.sel[recentTools] == i, r.col)}
		}
		return out
	}, slices.Equal)
	r.toolList = ui.List(items.Get, func(it recentItem) string { return it.key }, func(it recentItem, _ ui.ListRow) {
		t := recentToolWindows()[r.tools[it.i]]
		chosen := r.sel[recentTools] == it.i && r.col == recentTools
		a.recentPopupRow(recentTools, it.i, it.key).Children(func() {
			color := theme.Of().Muted
			if chosen {
				color = theme.OnAccent
			}
			glyph.Draw(t.icon, 16, color)
			ui.Text(t.label()).Style(style.Grow(1), style.SingleLine(true))
			if keys := commandKeyLabel(t.command); keys != "" {
				muted := theme.Of().Muted
				if chosen {
					muted = theme.OnAccentMuted
				}
				ui.Text(keys).Style(style.FontSize(widget.FontSize(11)), style.TextColor(muted))
			}
		})
	}).Style(style.Grow(1), style.Width(style.Fill)).Label(locales.RecentToolWindows())
}

func (a *App) recentFileColumn() {
	r := &a.recentPop
	on(a, func() bool { return len(r.files) == 0 }, func(empty bool) {
		if empty {
			ui.Text(a.text(func() string {
				if r.edited {
					return locales.RecentNoEdited()
				}
				return locales.MsgNoMatches()
			})).Style(style.TextColor(theme.Of().Muted), style.Padding(8))
			return
		}
		items := ui.NewMemoFunc(func() []recentItem {
			a.track()
			out := make([]recentItem, len(r.files))
			for i, f := range r.files {
				_, status := a.treeGitStatus(joinRoot(a.root, f.Path))
				out[i] = recentItem{i, fmt.Sprint(f.Path, f.Hits, r.sel[recentFiles] == i, r.col, status)}
			}
			return out
		}, slices.Equal)
		r.fileList = ui.List(items.Get, func(it recentItem) string { return it.key }, func(it recentItem, _ ui.ListRow) {
			f := r.files[it.i]
			chosen := r.sel[recentFiles] == it.i && r.col == recentFiles
			dir, name := filepath.Split(filepath.FromSlash(f.Path))
			_, status := a.treeGitStatus(joinRoot(a.root, f.Path))
			a.recentPopupRow(recentFiles, it.i, it.key).Children(func() {
				glyph.File(name, 16)
				nameColor := theme.Of().GitFileColor(status)
				if chosen {
					nameColor = theme.OnAccent
				}
				widget.HighlightTextStyle(name, f.Hits, len(f.Path)-len(name), 13, nameColor)
				dirColor := theme.Of().Muted
				if chosen {
					dirColor = theme.OnAccentMuted
				}
				widget.HighlightTextStyle(strings.TrimSuffix(filepath.ToSlash(dir), "/"), f.Hits, 0, 11, dirColor)
			})
		}).Style(style.Grow(1), style.Width(style.Fill)).Label(locales.Files())
	})
}

// commandKeyLabel is the label of command name's keys, if it has any.
func commandKeyLabel(name string) string {
	if name == "" {
		return ""
	}
	for _, cmd := range commands() {
		if cmd.name == name && cmd.key != "" {
			return widget.KeyLabel(cmd.mods, cmd.key)
		}
	}
	return ""
}
