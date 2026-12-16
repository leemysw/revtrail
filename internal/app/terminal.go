// INPUT: mygo 终端控件与 terminalide。
// OUTPUT: 终端面板、标签与启动（编辑器底色，分成标签组见 terminal_groups.go），终端链接（路径、file:// 与编辑器 URL）在 Revtrail 中打开，Move To 底部 / 右侧，以及编辑区与底部（Terminal、Git 或 Find）/ 右侧工具窗口（Notifications 在上、Terminal 在下）的分栏。
// POS: Terminal 工具窗口（底部或右侧）与编辑区四周工具窗口的布局。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/terminalide"
	"revtrail/internal/theme"
	"revtrail/internal/uri"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

// Terminal sessions run in PTYs backed by Ghostty. Hiding the tool window keeps them alive.

type panelView uint8

const (
	panelTerminal panelView = iota
	panelOutput
	panelTasks
)

// toolWin names a tool window of the panels around the editors.
type toolWin uint8

const (
	noToolWin toolWin = iota
	terminalWin
	gitWin
)

// termPanel is the state of the panels around the editors: the Terminal
// tool window (its terminals, Output and Tasks), at the bottom or on the
// right, and the Git tool window at the bottom.
type termPanel struct {
	ide       *terminalide.Server
	selection terminalSelection
	open      bool // the Terminal tool window is shown
	view      panelView
	log       bool        // the Git tool window is shown
	usages    bool        // the Find tool window is shown
	maximized toolWin     // the tool window taking the editors' place
	layout    *termLayout // the groups of tabs (terminal_groups.go); nil without a terminal
	group     *termGroup  // the group last used, which New Terminal adds to
	pct       float32     // the editors' share of the height, as a percentage
	rightPct  float32     // the editors' share of the width beside the right panel
	profiles  []termProfile
	agents    []termProfile
	agent     int
	dialog    *termDialog
	pending   []func()
	loading   bool  // the emulator's library is loading
	loadErr   error // it could not
	focus     *termPane
	focused   bool         // a terminal had the keyboard in the last frame
	dropTo    stripeTarget // the stripe the Terminal's button is dragged over (tool_window_bar.go)
}

// termTab is a tab of the Terminal, as IntelliJ's: one terminal.
type termTab struct {
	name string // as the tab bar shows it, "Local (2)"
	base string // the name of what it runs, "Local", numbered into name
	pane *termPane
}

// termPane is one terminal.
type termPane struct {
	term    *terminal.Terminal
	title   string
	command []string
	dir     string
	find    termFind // the find bar (terminal_find.go)
}

// newTerm makes a terminal running the user's shell in the workspace.
// Its callbacks come from the terminal's goroutines: they go through
// post, and are dropped once the pane or the workspace is gone.
func (a *App) newTerm(p *termPane) error {
	gen := a.gen
	cmd, env := a.terminalLaunch(p.command)
	light, dark := terminalThemes()
	t, err := terminal.New(terminal.Options{
		Dir: p.dir, Command: cmd,
		Theme: light, DarkTheme: dark,
		Font:             a.terminalFont(),
		ShellIntegration: true,
		Cursor: func() terminal.CursorStyle {
			switch a.cfg.TermCursor {
			case "bar":
				return terminal.CursorBar
			case "underline":
				return terminal.CursorUnderline
			}
			return terminal.CursorBlock
		}(),
		NoBlink:     a.cfg.TermCursorNoBlink,
		OptionAsAlt: a.cfg.TermOptionAsAlt,
		CopyOnSelect: map[bool]terminal.CopyOnSelect{
			true: terminal.CopyOnSelectClipboard,
		}[a.cfg.TermCopyOnSelect],
		RightClick: func() terminal.RightClickAction {
			switch a.cfg.TermRightClick {
			case "paste":
				return terminal.RightClickPaste
			case "copyOrPaste":
				return terminal.RightClickCopyOrPaste
			}
			return terminal.RightClickContextMenu
		}(),
		ClipboardRead: func() terminal.ClipboardAccess {
			switch a.cfg.TermClipboard {
			case "allow":
				return terminal.ClipboardAllow
			case "deny":
				return terminal.ClipboardDeny
			}
			return terminal.ClipboardAsk
		}(),
		Scrollback: func() int {
			v := a.cfg.TermScrollback
			if v == 0 {
				v = 4
			}
			if v < 0 {
				return -1
			}
			return v << 20
		}(),
		Env:              env,
		ScrollMultiplier: a.terminalScrollMultiplier(),
		MinimumContrast:  float32(a.cfg.TermMinContrast),
		OnTitle: func(title string) {
			a.post.Post(func() {
				if a.gen == gen {
					p.title = title
				}
			})
		},
		OnBell: func() {
			a.post.Post(func() {
				if a.gen == gen {
					title := p.title
					if title == "" {
						title = locales.MsgTerminal()
					}
					a.notifyEvent(notifyWaiting, title, locales.MsgNotifyWhenATerminalOrAgentNeedsYou())
				}
			})
		},
		OnNotify: func(title, body string) {
			a.post.Post(func() {
				if a.gen == gen {
					if title == "" {
						title = p.title
					}
					if title == "" {
						title = locales.MsgTerminal()
					}
					a.notifyEvent(notifyWaiting, title, body)
				}
			})
		},
		OnExit: func(int) {
			a.post.Post(func() {
				if a.gen == gen {
					a.closePane(p)
				}
			})
		},
		OpenLink: func(link string) bool { return a.openTermLink(p, link) },
		OnKey: func(mods ui.Modifiers, key ui.Key) bool {
			if !termFindKey(mods, key) {
				return false
			}
			a.openTermFind(p)
			return true
		},
		OnSearch: func(s terminal.SearchStatus) {
			a.post.Post(func() {
				if a.gen == gen {
					p.find.status = s
				}
			})
		},
	})
	if err != nil {
		if a.term.layout == nil {
			a.term.closeIDE()
		}
		return err
	}
	p.term = t
	return nil
}

// terminalThemes are the terminal's colors in either appearance: the
// editor's background and the window's text, as GoLand's Terminal tool
// window draws, with the plugin's colors for programs.
func terminalThemes() (light, dark *terminal.Theme) {
	light, dark = terminal.LightTheme(), terminal.DarkTheme()
	light.Background, light.Foreground = theme.Light.Editor, theme.Light.Text
	dark.Background, dark.Foreground = theme.Dark.Editor, theme.Dark.Text
	return light, dark
}

// withTerminal runs fn once the emulator's library is loaded, which may
// download it the first time under go run and go test, off the UI
// thread; packaged apps carry it.
func (a *App) withTerminal(fn func()) {
	tp := &a.term
	if tp.loadErr != nil {
		return
	}
	if termLoaded {
		fn()
		return
	}
	tp.pending = append(tp.pending, fn)
	if tp.loading {
		return
	}
	tp.loading = true
	gen := a.gen
	go func() {
		err := terminal.Load()
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			queued := tp.pending
			tp.pending = nil
			tp.loading = false
			if err != nil {
				tp.loadErr = err
				return
			}
			termLoaded = true
			for _, start := range queued {
				start()
			}
		})
	}()
}

var termLoaded bool

// toggleTerminal shows or hides the panel, with a terminal in it.
// toggleMaximized maximizes w, or restores it.
func (tp *termPanel) toggleMaximized(w toolWin) {
	if tp.maximized == w {
		tp.maximized = noToolWin
	} else {
		tp.maximized = w
	}
}

// openTerminalWindow shows the Terminal tool window at view. At the
// bottom it takes the Git tool window's place, as IntelliJ's tool windows
// sharing a side do.
func (a *App) openTerminalWindow(view panelView) {
	tp := &a.term
	tp.open, tp.view = true, view
	if view != panelTerminal {
		tp.focus = nil
	}
	if !a.cfg.TerminalRight {
		a.hideGitWindow()
		a.hideUsagesWindow()
	}
}

// moveTerminal is the Terminal tool window's Move To: to the right, or
// back to the bottom, where it takes the Git tool window's place.
func (a *App) moveTerminal(right bool) {
	if a.cfg.TerminalRight == right {
		return
	}
	a.cfg.TerminalRight = right
	if a.term.maximized == terminalWin {
		a.term.maximized = noToolWin
	}
	if !right && a.term.open {
		a.hideGitWindow()
		a.hideUsagesWindow()
	}
	a.saveConfigSoon()
}

// terminalMoveTo adds the Terminal tool window's Move To, as IntelliJ's
// options and stripe button menus have it.
func (a *App) terminalMoveTo(m *ui.Menu) {
	m.Submenu(locales.ToolMoveTo(), func(sub *ui.Menu) {
		sub.Item(locales.ToolSideBottom()).Checked(!a.cfg.TerminalRight).OnClick(a.do(func() {
			a.moveTerminal(false)
		}))
		sub.Item(locales.ToolSideRight()).Checked(a.cfg.TerminalRight).OnClick(a.do(func() {
			a.moveTerminal(true)
		}))
	})
}

func (a *App) toggleTerminal() {
	tp := &a.term
	if tp.open && tp.view == panelTerminal {
		a.hideTerminal()
		return
	}
	a.showTerminal()
}

func (a *App) hideTerminal() {
	tp := &a.term
	tp.open, tp.focused = false, false
	tp.focus = nil
	if tp.maximized == terminalWin {
		tp.maximized = noToolWin
	}
	if a.focus != nil {
		a.focusEditor = a.focus.eds[a.focus.active]
	}
}

func (a *App) showTerminal() {
	if a.root == "" {
		return
	}
	tp := &a.term
	a.openTerminalWindow(panelTerminal)
	a.focusEditor = nil
	if t := tp.current(); t != nil {
		tp.focus = t.pane
	} else if !tp.loading {
		a.newTerminalTab()
	}
}

func (a *App) newTerminalTab() { a.newTerminalTabIn("") }

// newTerminalTabIn starts a terminal in dir, the workspace when "", as
// IntelliJ's Open In › Terminal.
func (a *App) newTerminalTabIn(dir string) {
	var cmd []string
	if a.cfg.TermShell != "" {
		cmd = []string{a.cfg.TermShell}
	}
	a.startTerminalIn(termProfile{locales.TermLocal(), cmd}, dir)
}

func (a *App) startTerminal(profile termProfile) { a.startTerminalIn(profile, "") }

func (a *App) startTerminalIn(profile termProfile, dir string) {
	a.openTerminal(profile, dir, a.term.group, termInto)
}

// openTerminal starts profile in dir, the workspace when "", in a tab put
// at side of g.
func (a *App) openTerminal(profile termProfile, dir string, g *termGroup, side termSide) {
	if a.root == "" {
		return
	}
	tp := &a.term
	a.openTerminalWindow(panelTerminal)
	if dir == "" {
		dir = a.root
	}
	a.focusEditor = nil
	a.withTerminal(func() {
		p := &termPane{title: profile.name, command: profile.cmd, dir: dir}
		if err := a.newTerm(p); err != nil {
			a.note(locales.MsgCouldNotStartATerminal()+err.Error(), true)
			return
		}
		tab := &termTab{name: tp.uniqueTermName(profile.name), base: profile.name, pane: p}
		tp.placeTab(tab, g, side)
		if tp.open && tp.view == panelTerminal {
			tp.focus = p
		}
	})
}

// closePane closes the tab of p, as its shell exits.
func (a *App) closePane(p *termPane) {
	if t := a.term.tabOf(p); t != nil {
		a.closeTermTab(t)
	}
}

func (a *App) closeTermTab(tab *termTab) {
	tp := &a.term
	if tp.groupOf(tab) == nil {
		return
	}
	tab.pane.term.Close()
	tp.takeTab(tab)
	switch {
	case tp.layout == nil:
		tp.focus = nil
		tp.closeIDE()
		if tp.view == panelTerminal {
			a.hideTerminal()
		}
	case tp.focus == tab.pane:
		tp.focus = nil
		if tp.open && tp.view == panelTerminal {
			tp.focus = tp.current().pane
		}
	}
}

// closeTerminals ends every terminal, as the workspace closes.
func (a *App) closeTerminals() {
	a.term.closeIDE()
	for _, tab := range a.term.tabs() {
		if tab.pane.term != nil {
			tab.pane.term.Close()
		}
	}
	pct := a.term.pct
	a.term = termPanel{pct: pct, loadErr: a.term.loadErr}
}

func shellName() string {
	if sh := os.Getenv("SHELL"); sh != "" {
		return filepath.Base(sh)
	}
	return "shell"
}

// termLink matches a path printed with a line, and a column: main.go:12:3.
var termLink = regexp.MustCompile(`^(.+?)(?::(\d+))?(?::(\d+))?$`)

// termFragment matches a file URL's line, and column: #L12, #L12C3, #12,
// #L12-L20.
var termFragment = regexp.MustCompile(`^L?(\d+)(?:C(\d+))?(?:-.*)?$`)

// editorURLSchemes are the editors whose file URLs (vscode://file/a.go:12)
// coding agents such as Codex print.
var editorURLSchemes = []string{"vscode", "vscode-insiders", "vscodium", "cursor", "windsurf"}

// termLinkPath is the local path a terminal's link names, and its line
// and column from 1 (0 when not given): a path printed as text, a file
// hyperlink of this machine (as ls --hyperlink, ripgrep and coding agents
// print) or an editor's file URL. ok is false for any other link.
func termLinkPath(link string) (path string, line, col int, ok bool) {
	if strings.Contains(link, "://") {
		u, err := url.Parse(link)
		if err != nil {
			return "", 0, 0, false
		}
		scheme := strings.ToLower(u.Scheme)
		switch {
		case scheme == "file":
			if !localHost(u.Host) {
				return "", 0, 0, false
			}
			if m := termFragment.FindStringSubmatch(u.Fragment); m != nil {
				line, _ = strconv.Atoi(m[1])
				col, _ = strconv.Atoi(m[2])
			}
			p, err := uri.ToPath((&url.URL{Scheme: "file", Path: u.Path}).String())
			if err != nil {
				return "", 0, 0, false
			}
			link = p
		case slices.Contains(editorURLSchemes, scheme) && strings.EqualFold(u.Host, "file"):
			link = u.Path
			if runtime.GOOS == "windows" && len(link) >= 3 && link[0] == '/' && link[2] == ':' {
				link = link[1:] // /C:/x
			}
			link = filepath.FromSlash(link)
		default:
			return "", 0, 0, false
		}
	}
	m := termLink.FindStringSubmatch(link)
	if m == nil {
		return "", 0, 0, false
	}
	if m[2] != "" {
		line, _ = strconv.Atoi(m[2])
		col, _ = strconv.Atoi(m[3])
	}
	return m[1], line, col, true
}

// localHost reports whether a file URL's host is this machine.
func localHost(host string) bool {
	if host == "" || strings.EqualFold(host, "localhost") {
		return true
	}
	name, err := os.Hostname()
	trim := func(h string) string { return strings.TrimSuffix(strings.ToLower(h), ".local") }
	return err == nil && trim(host) == trim(name)
}

// openTermLink opens in Revtrail what a Cmd+click on a terminal's link
// names, as IntelliJ's terminal does: a file in the editor, at its line
// and column, and a folder of the project in the project view. Any other
// link, a web page's or a folder outside the project, opens with the
// system. It runs on the UI thread.
func (a *App) openTermLink(p *termPane, link string) bool {
	path, line, col, ok := termLinkPath(link)
	if !ok {
		return false
	}
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[2:])
		}
	}
	if !filepath.IsAbs(path) {
		dir := a.root
		if p.term != nil && p.term.Dir() != "" {
			dir = p.term.Dir()
		}
		path = filepath.Join(dir, path)
	}
	path = filepath.Clean(path)
	fi, err := os.Stat(path)
	switch {
	case err != nil:
		return false
	case fi.IsDir():
		if a.root == "" || !workspace.Within(a.root, path) {
			return false
		}
		a.selectInProject(path)
		return true
	}
	var pos *editor.Pos
	if line > 0 {
		pos = &editor.Pos{Line: line - 1, Col: max(col-1, 0)}
	}
	a.cancelNav()
	a.openFile(path, pos)
	if st := a.activeEditor(); st != nil {
		a.focusEditor = st
	}
	return true
}

// ----- View -----

// editorsAndPanel lays out the editors with the tool windows around
// them, as IntelliJ's: on the right beside them Notifications above the
// Terminal, when it is moved there, and at the bottom the Terminal or
// the Git tool window, under the editors and the right ones both. A
// maximized tool window takes the place of all.
// panelLayout is which tool windows are around the editors.
type panelLayout struct {
	maximized          int // 0, or 1 for the Terminal, 2 for Git
	notices, termRight bool
	bottom             int // 0, or 1 for the Terminal, 2 for Git, 3 for Find
}

func (a *App) panelLayout() panelLayout {
	tp := &a.term
	switch {
	case tp.maximized == terminalWin && tp.open:
		return panelLayout{maximized: 1}
	case tp.maximized == gitWin && tp.log:
		return panelLayout{maximized: 2}
	}
	l := panelLayout{notices: a.notices.open, termRight: tp.open && a.cfg.TerminalRight}
	switch {
	case tp.open && !a.cfg.TerminalRight:
		l.bottom = 1
	case tp.log:
		l.bottom = 2
	case tp.usages && a.usages != nil:
		l.bottom = 3
	}
	return l
}

func (a *App) editorsAndPanel(editors func()) {
	tp := &a.term
	if tp.pct <= 0 {
		tp.pct = float32(a.cfg.EditorPanelPct())
	}
	if tp.rightPct <= 0 {
		tp.rightPct = float32(a.cfg.EditorRightPanelPct())
	}
	on(a, a.panelLayout, func(l panelLayout) {
		switch l.maximized {
		case 1:
			a.terminalPanel()
			return
		case 2:
			a.gitPanel()
			return
		}
		var right func()
		switch {
		case l.notices && l.termRight:
			right = func() {
				widget.SplitPanes(ui.SplitVerticalPercent, bind(a, &a.notices.pct, nil), a.notificationsPanel, a.terminalPanel).Style(style.Width(style.Fill), style.Height(style.Fill))
			}
		case l.notices:
			right = a.notificationsPanel
		case l.termRight:
			right = a.terminalPanel
		}
		top := editors
		if right != nil {
			top = func() {
				// The editors' background meets the right tool windows' in
				// the dark appearance: GoLand draws the separator color
				// between them.
				share := bind(a, &tp.rightPct, func() {
					a.cfg.RightPanelPct = float64(tp.rightPct)
					a.saveConfigSoon()
				})
				widget.SplitPanesLine(theme.Of().Separator, ui.SplitPercent, share, editors, right).Style(style.Width(style.Fill), style.Height(style.Fill))
			}
		}
		var bottom func()
		switch l.bottom {
		case 1:
			bottom = a.terminalPanel
		case 2:
			bottom = a.gitPanel
		case 3:
			bottom = a.usagesPanel
		}
		if bottom == nil {
			top()
			return
		}
		share := bind(a, &tp.pct, func() {
			a.cfg.PanelPct = float64(tp.pct)
			a.saveConfigSoon()
		})
		widget.SplitPanes(ui.SplitVerticalPercent, share, top, bottom).Style(style.Grow(1), style.Width(style.Fill))
	})
}

// terminalPanel is the Terminal tool window: GoLand draws it in the
// editor's background, its split's divider or the toolbar's border when
// maximized its edge. Its terminals' groups have each a tab bar; Output,
// Tasks and the terminal while it loads, the one of the group last used.
func (a *App) terminalPanel() {
	tp := &a.term
	panel := ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Of().Editor))
	panel.Children(func() {
		on(a, func() any {
			switch {
			case tp.view == panelTasks:
				return "tasks"
			case tp.view == panelOutput:
				return "output"
			case tp.loadErr != nil:
				return tp.loadErr
			case tp.loading:
				return "loading"
			case tp.layout != nil:
				return tp.layout.shape()
			}
			return nil
		}, func(any) {
			if tp.view == panelTerminal && tp.loadErr == nil && !tp.loading && tp.layout != nil {
				a.termGroups(tp.layout)
				return
			}
			always := func() bool { return true }
			a.terminalHeader(func() *termGroup { return tp.group }, always, always)
			ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
				switch {
				case tp.view == panelTasks:
					a.taskView()
				case tp.view == panelOutput:
					a.logView()
				case tp.loadErr != nil:
					a.message(locales.TerminalUnavailable(), tp.loadErr.Error(), "", nil)
				case tp.loading:
					ui.Row().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
						ui.Spinner()
						ui.Text(locales.MsgLoadingTheTerminal()).Style(style.TextColor(theme.Of().Muted))
					})
				}
			})
		})
	})
	ui.Watch(func() bool { a.track(); return tp.view == panelTerminal && panel.FocusWithin() }, func(focused, _ bool) {
		if focused && !tp.focused {
			a.saveOnFocusLoss()
		}
		if tp.focused != focused {
			a.do(func() { tp.focused = focused })()
		}
	})
}

func (a *App) terminalScrollMultiplier() terminal.ScrollMultiplier {
	return terminal.ScrollMultiplier{
		Precision: float32(a.cfg.TermScrollPrecision),
		Discrete:  float32(a.cfg.TermScrollDiscrete),
	}
}

func (a *App) terminalFont() terminal.Font {
	f := terminal.Font{Family: a.cfg.TermFontFamily, Size: float32(a.cfg.TerminalFontSize()), Weight: a.cfg.TermFontWeight, Thicken: a.cfg.TermThicken}
	const promptFonts = "MesloLGS NF, MesloLGS Nerd Font Mono, JetBrainsMono Nerd Font Mono"
	if f.Family == "" {
		f.Family = promptFonts + ", Menlo, monospace"
	}
	if fallback := strings.TrimSpace(a.cfg.TermFontFallback); fallback != "" {
		f.Family += ", " + fallback
	}
	f.Family += ", Symbols Nerd Font Mono"
	if a.cfg.TermFontFamily != "" {
		f.Family += ", " + promptFonts + ", monospace"
	}
	if a.cfg.TermLineHeight >= -20 && a.cfg.TermLineHeight <= 100 {
		f.LineHeight = float32(1 + a.cfg.TermLineHeight/100)
	}
	if a.cfg.TermNoLigatures {
		f.Features = append([]string{"-liga", "-calt"}, f.Features...)
	}
	if len(a.cfg.TermFontFeatures) > 0 {
		f.Features = append(slices.Clone(a.cfg.TermFontFeatures), f.Features...)
	}
	return f
}

// applyTerminalPrefs gives running terminals the Terminal pane's settings.
func (a *App) applyTerminalPrefs() {
	cos := terminal.CopyOnSelect(0)
	if a.cfg.TermCopyOnSelect {
		cos = terminal.CopyOnSelectClipboard
	}
	scroll := a.terminalScrollMultiplier()
	for _, tab := range a.term.tabs() {
		if p := tab.pane; p.term != nil {
			p.term.SetFont(a.terminalFont())
			p.term.SetCopyOnSelect(cos)
			p.term.SetMinimumContrast(float32(a.cfg.TermMinContrast))
			p.term.SetScrollMultiplier(scroll)
		}
	}
}

// refreshTerminalThemes applies the active color theme preset to all running
// terminal panes.
func (a *App) refreshTerminalThemes() {
	light, dark := terminalThemes()
	for _, tab := range a.term.tabs() {
		if p := tab.pane; p.term != nil {
			p.term.SetTheme(light, dark)
		}
	}
}
