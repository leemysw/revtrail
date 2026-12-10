// INPUT: 工作区、语言服务器状态与项目列表。
// OUTPUT: 顶部工具栏（项目徽标、设置按钮）、状态栏（路径、光标、行分隔符、编码、缩进）、项目选择器与活动指示。
// POS: 窗口顶部与底部的条。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/glyph"
	"revtrail/internal/langserver"
	"revtrail/internal/languages"
	"revtrail/internal/mdview"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

// The native title bar and its traffic lights share this logical height,
// GoLand's main toolbar's.
const toolbarHeight = 32

// toolbarFontSize is the project and branch names' size in GoLand's main
// toolbar, which stays as it is when the UI font grows.
const toolbarFontSize = 13

func (a *App) toolbar() {
	c := ui.Current()
	bar := c.TitleBar()
	pal := theme.Of()
	padding := func() s.Edges {
		b := bar.Get()
		left := max(b.Left, 6) + 6
		if h, ok := a.host.(*windowHost); ok && b.Left > 0 && placeTrafficLights(h.win) {
			left = trafficLightsEnd
		}
		return s.Edges{Right: b.Right + 6, Left: left}
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(func() float32 { return max(bar.Get().Height, toolbarHeight) }), s.Padding(padding), s.Gap(4), s.Align(s.Center), s.Background(pal.TitleBar), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0)).DragWindow().Children(func() {
		a.when(func() bool { return a.root != "" }, func() {
			a.projectTitle()
			a.branchButton()
		})
		a.when(func() bool { return a.git.root != "" }, func() {
			widget.IconButtonWithState(glyph.Pull, locales.BranchUpdate(), locales.BranchUpdate()+" ("+widget.KeyLabel("Cmd+", "T")+")", false, a.flag(func() bool { return a.git.busy || len(a.tracked()) == 0 }), 5).OnClick(a.do(a.reviewUpdate))
			widget.IconButtonWithState(glyph.Push, locales.BranchPush(), locales.BranchPush()+" ("+widget.KeyLabel("Shift+Cmd+", "K")+")", false, a.flag(func() bool { return a.git.busy }), 5).OnClick(a.do(a.reviewPush))
		}, func() {
			widget.IconButtonWithState(glyph.Back, "Go Back", "Go Back", false, a.flag(func() bool { return len(a.hist.Back) == 0 }), 6).OnClick(a.do(a.goBack))
			widget.IconButtonWithState(glyph.Forward, "Go Forward", "Go Forward", false, a.flag(func() bool { return len(a.hist.Forward) == 0 }), 6).OnClick(a.do(a.goForward))
		})
		ui.Box().Style(s.Grow(1))
		widget.IconButton(glyph.Search, locales.Search(), commandLabel("Search Everywhere"), false).OnClick(a.do(a.searchEverywhere))
		widget.IconButton(glyph.Gear, locales.Settings(), locales.Settings(), false).OnClick(a.do(a.host.OpenSettings))
	})
}

// statusBar is IntelliJ's: where the file is, as a path of folders that
// each choose their row in the project view, what the app is doing, and
// the editor's caret, line separator, encoding and indent.
func (a *App) statusBar() {
	pal := theme.Of()
	ui.Row().Style(s.Height(24), s.Width(s.Fill), s.Padding(0, 10), s.Gap(10), s.Align(s.Center), s.Background(pal.Toolbar), s.BorderColor(pal.Hairline), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(2), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() { a.live(a.statusPath) })
		a.live(a.activityView)
		on(a, func() *editor.State {
			if st, d := a.activeEditor(), a.docs[a.activePath()]; st != nil && d != nil && d.buf != nil {
				return st
			}
			return nil
		}, func(st *editor.State) {
			if st != nil {
				a.editorStatus(st, a.docs[a.activePath()])
			}
		})
	})
}

// editorStatus is the status bar's widgets of the editor st of d.
func (a *App) editorStatus(st *editor.State, d *doc) {
	if isMarkdown(d.path) {
		stats := func() mdview.Stats {
			st.Version()
			return markdownWordStats(d)
		}
		statusWidget("md-words",
			func() string { return fmt.Sprintf(locales.MdWords(), stats().Words) },
			func() string {
				w := stats()
				return fmt.Sprintf(locales.MdWordStatsTip(), w.Words, w.Chars, w.CJK)
			},
		)
	}
	statusWidget("caret", func() string {
		pos := st.CursorPos()
		line := st.Buffer.Line(pos.Line)
		column := utf8.RuneCountInString(line[:min(pos.Col, len(line))]) + 1
		return fmt.Sprintf("%d:%d", pos.Line+1, column)
	}, func() string { return commandLabel("Go to Line") }).OnClick(a.do(func() {
		a.openQuickPanel(":")
	}))
	statusWidget("line-separator", a.text(func() string {
		if d.buf.LineEnding() == "\r\n" {
			return "CRLF"
		}
		return "LF"
	}), locales.StatusLineSeparator)
	statusWidget("encoding", a.text(func() string {
		if d.bom {
			return "UTF-8 BOM"
		}
		return "UTF-8"
	}), locales.StatusEncoding)
	statusWidget("indent", a.text(func() string { return indentLabel(st) }), locales.StatusIndent)
}

// statusPath is the status bar's path of the file, or of the row chosen
// in the project view while it has the keyboard.
func (a *App) statusPath() {
	pal := theme.Of()
	path := a.activePath()
	if a.navigator == navFiles && !a.sidebarOff {
		if selected, ok := a.treeSelected(); ok && !isPlaceholder(selected) && (path == "" || a.treeFocused()) {
			path = selected
		}
	}
	if d := a.docs[path]; d != nil && d.untitled {
		ui.Text(d.name).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true))
		return
	}
	if a.root == "" || !workspace.Within(a.root, path) {
		if path != "" {
			ui.Text(tildePath(path)).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true), s.Shrink(1))
		}
		return
	}
	crumbs := []string{a.root}
	if path != a.root {
		rel := workspace.RelPath(a.root, path)
		at := a.root
		for _, part := range strings.Split(rel, "/") {
			at = filepath.Join(at, part)
			crumbs = append(crumbs, at)
		}
	}
	for i, p := range crumbs {
		if i > 0 {
			glyph.Draw(glyph.Chevron, 9, pal.Dim)
		}
		b := ui.ButtonBase().Key(p).Label(filepath.Base(p)).Tooltip(tildePath(p)).Style(s.Height(20), s.Padding(0, 4), s.Gap(4), s.Radius(4), s.Align(s.Center), s.MinWidth(0), s.Shrink(1), s.Hover(s.Background(pal.Pill))).KeepFocus()
		b.Children(func() {
			last := i == len(crumbs)-1
			if p == a.root {
				glyph.DrawFolder(13)
			} else if last && !a.isTreeDir(p) {
				glyph.File(filepath.Base(p), 13)
			}
			ui.Text(filepath.Base(p)).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		})
		b.OnClick(a.do(func() { a.selectInProject(p) }))
	}
}

// statusWidget is one of the status bar's widgets on the right.
func statusWidget[L, T s.StringValue](key string, label L, tip T) ui.Element {
	b := ui.ButtonBase().Key(key).Label(tip).Tooltip(tip).Style(s.Height(20), s.Padding(0, 5), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Hover(s.Background(theme.Of().Pill))).KeepFocus()
	b.Children(func() {
		ui.Text(label).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted), s.SingleLine(true))
	})
	return b
}

// indentLabel is how the editor indents, as IntelliJ's status bar says
// it: "4 spaces", or "Tab".
func indentLabel(st *editor.State) string {
	lang := st.Buffer.Language()
	size := st.TabSize
	if size <= 0 && lang != nil {
		size = lang.TabSize
	}
	if size <= 0 {
		size = 4
	}
	if st.Indent == editor.IndentTabs || st.Indent == editor.IndentAuto && lang != nil && lang.HardTabs {
		return locales.StatusTab()
	}
	return fmt.Sprintf(locales.StatusSpaces(), size)
}

func titleMenuButton(label, tip string, open func() bool) ui.Element {
	return ui.ButtonBase().Key(label).Label(label).Tooltip(tip).Style(s.Height(26), s.Padding(0, 10), s.Gap(6), s.Radius(6), s.MinWidth(0), s.Shrink(1),
		s.When(open, s.Background(theme.Of().Pill)), s.Hover(s.Background(theme.Of().Pill)), s.Pressed(s.Background(theme.Of().Pill))).KeepFocus()
}

type projectPicker struct {
	open   bool
	button ui.Element
}

// titlePickerPanel is a panel of a title bar's button anchor, as the
// project and branch pickers: a press outside it closes it.
func titlePickerPanel(a *App, anchor ui.Element, preferredWidth float32, open *bool, body func(available func() float32)) {
	size := ui.Current().Size()
	rect := anchor.Bounds()
	width := func() float32 { return min(preferredWidth, size.Get().Width-12) }
	top := rect.Y + rect.H + 4
	ui.Overlay(func() {
		back := ui.Box().Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0)).Modal()
		back.OnClick(a.do(func() { *open = false }))
		// The panel goes inside the backdrop: what a Modal leaves out is inert.
		back.Children(func() {
			panel := ui.Column().Style(s.Position(s.Absolute), s.Left(func() float32 { return max(6, min(rect.X, size.Get().Width-width()-6)) }), s.Top(top), s.Width(width), s.Padding(6), s.Gap(4), s.Radius(7), s.Background(theme.Of().Popover), s.BorderWidth(1), s.BorderColor(theme.Of().PopoverEdge), s.Shadow(s.BoxShadow{X: 0, Y: 6, Blur: 20, Spread: 0, Color: theme.Shade(.28)}))
			panel.OnClick(a.do(func() {}))
			panel.Children(func() { body(func() float32 { return size.Get().Height - top - 6 }) })
		})
	})
}

func (a *App) projectTitle() {
	p := &a.projectPicker
	b := titleMenuButton(locales.MsgSwitchProject(), tildePath(a.root), a.flag(func() bool { return p.open })).Ref(&p.button)
	b.OnClick(a.do(func() {
		a.git.picker.open = false
		p.open = !p.open
	}))
	b.Style(s.Padding(0, 8, 0, 4))
	b.Children(func() {
		projectBadge(a.root, 16)
		ui.Text(a.text(func() string { return filepath.Base(a.root) })).Style(s.FontSize(toolbarFontSize), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
		glyph.Draw(glyph.Restore, 16, theme.Of().Muted)
	})
}

// openFolderItem is the project picker's last row, which opens the folder
// chooser.
const openFolderItem = "\x00open"

func (a *App) projectPickerPanel() {
	p := &a.projectPicker
	titlePickerPanel(a, p.button, 320, &p.open, func(available func() float32) {
		pal := theme.Of()
		query := ui.NewSignal("")
		items := ui.NewMemoFunc(func() []string {
			a.track()
			q := strings.ToLower(strings.TrimSpace(query.Get()))
			var paths []string
			for _, path := range a.cfg.Recent {
				if strings.Contains(strings.ToLower(tildePath(path)), q) {
					paths = append(paths, path)
				}
			}
			// The final row always opens the folder chooser.
			return append(paths, openFolderItem)
		}, slices.Equal)
		selected := ui.NewSignal(max(0, slices.Index(a.cfg.Recent, a.root)))
		var list *ui.ListElement[string, string]
		choose := a.do(func() {
			paths := items.Peek()
			i := min(selected.Peek(), len(paths)-1)
			p.open = false
			if paths[i] == openFolderItem {
				a.openFolderDialog()
			} else {
				a.openRecent(paths[i])
			}
		})
		step := func(by int) {
			selected.Set(max(0, min(len(items.Peek())-1, selected.Peek()+by)))
			list.ScrollTo(selected.Peek(), s.Center)
		}
		ui.Row().Style(s.Width(s.Fill), s.Height(29), s.Padding(0, 6), s.Gap(5), s.Align(s.Center), s.Radius(4), s.BorderWidth(1), s.BorderColor(pal.PopoverEdge)).Children(func() {
			glyph.Draw(glyph.Search, 14, pal.Muted)
			ui.TextInput(query).Placeholder(locales.Search()).OnSubmit(a.do(choose)).OnChange(a.do(func() { selected.Set(0) })).
				Key("project-search").Label(locales.MsgRecentProjects()).Style(s.Grow(1), s.MinWidth(0), s.BorderWidth(0), s.Background(s.Transparent)).AutoFocus().
				OnKey(func(ev ui.KeyEvent) bool {
					switch {
					case ev.Mods == 0 && ev.Key == ui.KeyEscape:
						a.do(func() { p.open = false })()
					case ev.Mods == ui.Cmd && ev.Key == ui.KeyO:
						selected.Set(len(items.Peek()) - 1)
						choose()
					case ev.Mods == 0 && ev.Key == ui.KeyDown:
						step(1)
					case ev.Mods == 0 && ev.Key == ui.KeyUp:
						step(-1)
					default:
						return false
					}
					return true
				})
		})
		list = ui.List(items, func(path string) string { return path }, func(path string, r ui.ListRow) {
			label, tip := locales.MsgOpenFolder(), locales.MsgOpenFolder()
			if path != openFolderItem {
				label, tip = projectLabel(a.cfg.Recent, path), tildePath(path)
			}
			row := ui.ButtonBase().KeepFocus().Style(s.Width(s.Fill), s.Height(24), s.Padding(1, 8), s.Gap(6), s.Radius(4), s.Align(s.Center),
				s.Dynamic(func() s.Attr {
					if selected.Get() == r.Index() {
						return s.Background(pal.ListSelection)
					}
					return s.Hover(s.Background(pal.Pill))
				})).Label(label).Tooltip(tip)
			if path == openFolderItem && len(a.cfg.Recent) > 0 {
				row.Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.Separator))
			}
			row.Children(func() {
				if path != openFolderItem {
					projectBadge(path, 16)
				} else {
					glyph.Draw(glyph.WelcomeOpen, 14, pal.Muted)
				}
				ui.Text(label).Style(s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Grow(1))
				if path == a.root {
					glyph.Draw(glyph.Check, 12, pal.Muted)
				}
				if path == openFolderItem {
					ui.Text(widget.KeyLabel("Cmd+", "O")).Style(s.TextColor(pal.Muted))
				}
			})
			row.OnClick(a.do(func() {
				selected.Set(r.Index())
				choose()
			}))
		})
		list.Style(s.Width(s.Fill), s.Height(func() float32 { return min(float32(len(items.Get())*24), 360, max(24, available()-50)) }))
		list.ScrollTo(selected.Peek(), s.Center)
	})
}

// projectBadge is the project's tile, as IntelliJ's beside the project's
// name: its initials on a color that its path picks.
func projectBadge(root string, size float32) {
	sum := 0
	for _, r := range root {
		sum = sum*31 + int(r)
	}
	color := theme.ProjectBadges[(sum%len(theme.ProjectBadges)+len(theme.ProjectBadges))%len(theme.ProjectBadges)]
	ui.Box().Style(s.Width(size), s.Height(size), s.Radius(5), s.Background(color), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
		ui.Text(projectInitials(filepath.Base(root))).Style(s.FontSize(size*0.5), s.FontWeight(s.Bold), s.TextColor(theme.OnAccent), s.SingleLine(true))
	})
}

// projectInitials are the first letters of a project name's first two
// words, as IntelliJ's tile: "plumb" is P, "my-app" is MA.
func projectInitials(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool { return r == '-' || r == '_' || r == '.' || r == ' ' })
	out := ""
	for _, w := range words[:min(2, len(words))] {
		r, _ := utf8.DecodeRuneInString(w)
		out += string(r)
	}
	if out == "" {
		out = "?"
	}
	return strings.ToUpper(out)
}

// projectLabel names a recent folder by its last part, and its parent's
// too where another recent folder has the same name, as Peek does.
func projectLabel(recent []string, p string) string {
	name := filepath.Base(p)
	for _, r := range recent {
		if r != p && filepath.Base(r) == name {
			return name + " — " + tildePath(filepath.Dir(p))
		}
	}
	return name
}

func (a *App) activeLang() (langKind, string) {
	if a.focus != nil {
		p := a.activePath()
		switch {
		case languages.TypeScriptLanguage(p) != "" && (a.cfg.JavaScript || !languages.JavaScript(p)):
			return langTS, "tsrs"
		case languages.PythonLanguage(p) != "":
			return langPython, "ty"
		case languages.ClangLanguage(p) != "":
			return langClang, "clangd"
		case languages.CMakeLanguage(p) != "":
			return langCMake, "cmake-language-server"
		}
	}
	return langGo, "gopls"
}

// activityView is the pill in the middle of the toolbar, as Xcode's: what
// the app is doing, and what went wrong.
func (a *App) activityView() {
	kind, name := a.activeLang()
	sl := a.langs[kind]
	state, serverErr := sl.state, sl.err
	retry := func() { a.retryServer(kind) }
	pill := ui.Row().Style(s.Height(16), s.MaxWidth(420), s.Shrink(1), s.Gap(5), s.Align(s.Center))
	pill.Children(func() {
		// The dot tells the state at a glance, as Peek's toolbar does: the
		// accent while work goes on, red when it went wrong.
		dot := theme.Of().Muted
		switch {
		case a.finding, a.git.syncing != "", a.find.running, state == langserver.Starting:
			dot = s.Palette.Accent
		case a.noticeError, state == langserver.Failed, a.watchErr != nil:
			dot = theme.Of().Err
		}
		if dot != theme.Of().Muted {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(dot), s.NoShrink(true))
		}
		switch {
		case a.finding:
			ui.Spinner().Style(s.FontSize(11))
			ui.Text(a.findingLabel).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted), s.SingleLine(true))
		case a.git.syncing != "":
			ui.Spinner().Style(s.FontSize(11))
			ui.Text(a.git.syncing).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted), s.SingleLine(true))
		case a.notice != "":
			t := ui.Text(a.notice).Style(s.FontSize(widget.FontSize(12)), s.SingleLine(true), s.Shrink(1)).Tooltip(a.notice)
			if a.noticeError {
				t.Style(s.TextColor(theme.Of().Err))
			}
			if state == langserver.Failed {
				ui.Button(locales.Retry()).Label(locales.MsgRetry()+name).Style(s.Padding(0, 6), s.FontSize(widget.FontSize(11))).OnClick(a.do(retry))
			}
		case a.find.running:
			ui.Spinner().Style(s.FontSize(11))
			ui.Text(locales.Searching()).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted))
		case state == langserver.Starting:
			ui.Spinner().Style(s.FontSize(11))
			ui.Text(locales.MsgStarting()+name+"…").Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted))
		case state == langserver.Failed:
			msg := name + " unavailable"
			if serverErr != nil {
				msg = name + ": " + widget.ShortErr(serverErr)
			}
			ui.Text(msg).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Err), s.SingleLine(true), s.Shrink(1))
			ui.Button(locales.Retry()).Label(locales.MsgRetry()+name).Style(s.Padding(0, 6), s.FontSize(widget.FontSize(11))).OnClick(a.do(retry))
		case a.watchErr != nil:
			ui.Text(locales.MsgNotWatchingForChanges()).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted)).Tooltip(a.watchErr.Error())
		}
	})
}
