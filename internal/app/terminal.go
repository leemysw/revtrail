// INPUT: mygo 终端控件与 terminalide。
// OUTPUT: 终端面板、标签、分屏与启动（编辑器底色），终端链接（路径、file:// 与编辑器 URL）在 Revtrail 中打开，Move To 底部 / 右侧，以及编辑区与底部 / 右侧工具窗口（Notifications 在上、Terminal 在下）的分栏。
// POS: Terminal 工具窗口（底部或右侧）与编辑区四周工具窗口的布局。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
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
	log       bool    // the Git tool window is shown
	maximized toolWin // the tool window taking the editors' place
	tabs      []*termTab
	active    *termTab
	pct       float32 // the editors' share of the height, as a percentage
	rightPct  float32 // the editors' share of the width beside the right panel
	lastShown *termTab
	profiles  []termProfile
	agents    []termProfile
	agent     int
	dialog    *termDialog
	pending   []func()
	loading   bool  // the emulator's library is loading
	loadErr   error // it could not
	focus     *termPane
	focused   bool // a terminal had the keyboard in the last frame
}

// Each session tab owns its split layout and remembers the focused terminal.
type termTab struct {
	name   string
	layout *termLayout
	active *termPane
}

// termPane is one terminal.
type termPane struct {
	term    *terminal.Terminal
	title   string
	command []string
	dir     string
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
	})
	if err != nil {
		if len(a.term.tabs) == 0 {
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
	}
	a.saveConfigSoon()
}

// terminalMoveTo adds the Terminal tool window's Move To, as IntelliJ's
// options and stripe button menus have it.
func (a *App) terminalMoveTo(m *ui.Menu) {
	m.Submenu(locales.ToolMoveTo(), func(sub *ui.Menu) {
		if sub.Item(locales.ToolSideBottom()).Checked(!a.cfg.TerminalRight).Chosen() {
			a.moveTerminal(false)
		}
		if sub.Item(locales.ToolSideRight()).Checked(a.cfg.TerminalRight).Chosen() {
			a.moveTerminal(true)
		}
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
	if tp.active != nil {
		tp.focus = tp.active.active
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
		name := profile.name
		for i := 2; slices.ContainsFunc(tp.tabs, func(t *termTab) bool { return t.name == name }); i++ {
			name = fmt.Sprintf("%s (%d)", profile.name, i)
		}
		tab := &termTab{name: name, layout: &termLayout{pane: p}, active: p}
		tp.tabs = append(tp.tabs, tab)
		tp.active = tab
		if tp.open && tp.view == panelTerminal {
			tp.focus = p
		}
	})
}

func (a *App) splitTerminal() { a.splitTerminalPane(false) }

func (a *App) splitTerminalPane(below bool) {
	tp := &a.term
	tab := tp.active
	if tab == nil {
		a.newTerminalTab()
		return
	}
	old := tab.active
	dir := old.dir
	if cwd := old.term.Dir(); filepath.IsAbs(cwd) && (len(old.command) == 0 || old.command[0] != "ssh") {
		dir = cwd
	}
	p := &termPane{command: old.command, dir: dir, title: tab.name}
	if err := a.newTerm(p); err != nil {
		a.note(locales.MsgCouldNotStartATerminal()+err.Error(), true)
		return
	}
	n := tab.layout.node(old)
	*n = termLayout{first: &termLayout{pane: old}, second: &termLayout{pane: p}, pct: 50, below: below}
	a.openTerminalWindow(panelTerminal)
	tab.active, tp.focus = p, p
}

type termLayout struct {
	pane          *termPane
	first, second *termLayout
	below         bool
	pct           float32
}

func (n *termLayout) node(p *termPane) *termLayout {
	if n.pane != nil {
		if n.pane == p {
			return n
		}
		return nil
	}
	if v := n.first.node(p); v != nil {
		return v
	}
	return n.second.node(p)
}
func (n *termLayout) leaves(out []*termPane) []*termPane {
	if n.pane != nil {
		return append(out, n.pane)
	}
	return n.second.leaves(n.first.leaves(out))
}
func (n *termLayout) remove(p *termPane) *termLayout {
	if n.pane == p {
		return nil
	}
	if n.pane != nil {
		return n
	}
	n.first = n.first.remove(p)
	n.second = n.second.remove(p)
	if n.first == nil {
		return n.second
	}
	if n.second == nil {
		return n.first
	}
	return n
}

func (a *App) closePane(p *termPane) {
	tp := &a.term
	for _, tab := range tp.tabs {
		if tab.layout.node(p) == nil {
			continue
		}
		if tab.layout.pane == p {
			a.closeTermTab(tab)
			return
		}
		p.term.Close()
		tab.layout = tab.layout.remove(p)
		if tab.active == p {
			tab.active = tab.layout.leaves(nil)[0]
			if tp.active == tab && tp.open && tp.view == panelTerminal {
				tp.focus = tab.active
			}
		}
		return
	}
}

func (a *App) closeTermTab(tab *termTab) {
	tp := &a.term
	i := slices.Index(tp.tabs, tab)
	if i < 0 {
		return
	}
	tp.tabs = slices.Delete(tp.tabs, i, i+1)
	for _, p := range tab.layout.leaves(nil) {
		p.term.Close()
	}
	if tp.active != tab {
		return
	}
	tp.active = nil
	tp.focus = nil
	if len(tp.tabs) == 0 {
		tp.closeIDE()
		if tp.view == panelTerminal {
			a.hideTerminal()
		}
	} else {
		tp.active = tp.tabs[min(i, len(tp.tabs)-1)]
		if tp.open && tp.view == panelTerminal {
			tp.focus = tp.active.active
		}
	}
}

// closeTerminals ends every terminal, as the workspace closes.
func (a *App) closeTerminals() {
	a.term.closeIDE()
	for _, tab := range a.term.tabs {
		for _, p := range tab.layout.leaves(nil) {
			if p.term != nil {
				p.term.Close()
			}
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
func (a *App) editorsAndPanel(c *ui.Context, editors func()) {
	tp := &a.term
	if tp.pct <= 0 {
		tp.pct = float32(a.cfg.EditorPanelPct())
	}
	if tp.rightPct <= 0 {
		tp.rightPct = float32(a.cfg.EditorRightPanelPct())
	}
	switch {
	case tp.maximized == terminalWin && tp.open:
		a.terminalPanel(c)
		return
	case tp.maximized == gitWin && tp.log:
		a.gitPanel(c)
		return
	}
	terminalRight := tp.open && a.cfg.TerminalRight
	var right func()
	switch {
	case a.notices.open && terminalRight:
		right = func() {
			widget.SplitPanes(c, ui.SplitVerticalPercent, &a.notices.pct, func() { a.notificationsPanel(c) }, func() { a.terminalPanel(c) }).Fill()
		}
	case a.notices.open:
		right = func() { a.notificationsPanel(c) }
	case terminalRight:
		right = func() { a.terminalPanel(c) }
	}
	top := editors
	if right != nil {
		top = func() {
			// The editors' background meets the right tool windows' in
			// the dark appearance: GoLand draws the separator color
			// between them.
			if widget.SplitPanesLine(c, theme.Of(c).Separator, ui.SplitPercent, &tp.rightPct, editors, right).Fill().Changed() {
				a.cfg.RightPanelPct = float64(tp.rightPct)
				a.saveConfigSoon()
			}
		}
	}
	var bottom func()
	switch {
	case tp.open && !a.cfg.TerminalRight:
		bottom = func() { a.terminalPanel(c) }
	case tp.log:
		bottom = func() { a.gitPanel(c) }
	}
	if bottom == nil {
		top()
		return
	}
	if widget.SplitPanes(c, ui.SplitVerticalPercent, &tp.pct, top, bottom).Grow(1).FillWidth().Changed() {
		a.cfg.PanelPct = float64(tp.pct)
		a.saveConfigSoon()
	}
}

// terminalPanel is the Terminal tool window: GoLand draws it in the
// editor's background, its split's divider or the toolbar's border when
// maximized its edge.
func (a *App) terminalPanel(c *ui.Context) {
	tp := &a.term
	panel := ui.Column(c.Key("terminal-window")).Fill().Background(theme.Of(c).Editor)
	panel.Children(func() {
		a.terminalHeader(c)
		ui.Column(c).Grow(1).FillWidth().Children(func() {
			switch {
			case tp.view == panelTasks:
				a.taskView(c)
			case tp.view == panelOutput:
				a.logView(c)
			case tp.loadErr != nil:
				a.message(c, locales.TerminalUnavailable(), tp.loadErr.Error(), "", nil)
			case tp.loading:
				ui.Row(c).Grow(1).FillWidth().Center().Gap(8).Children(func() {
					ui.Spinner(c)
					ui.Text(c, locales.MsgLoadingTheTerminal()).TextColor(theme.Of(c).Muted)
				})
			case tp.active != nil:
				a.paneSplit(c, tp.active, tp.active.layout)
			}
		})
	})
	focused := tp.view == panelTerminal && panel.FocusWithin()
	if focused && !tp.focused {
		a.saveOnFocusLoss()
	}
	tp.focused = focused
}

func (a *App) paneSplit(c *ui.Context, tab *termTab, n *termLayout) {
	if n.pane != nil {
		a.termPaneView(c, tab, n.pane)
		return
	}
	split := ui.SplitPercent
	if n.below {
		split = ui.SplitVerticalPercent
	}
	widget.SplitPanes(c.Key(n), split, &n.pct, func() { a.paneSplit(c, tab, n.first) }, func() { a.paneSplit(c, tab, n.second) }).Fill()
}

func (a *App) termPaneView(c *ui.Context, tab *termTab, p *termPane) {
	tp := &a.term
	box := ui.Column(c.Key(p)).Grow(1).Fill()
	if tab.layout.pane == nil && tab.active == p {
		box.DrawOver(func(pt *ui.Painter, r ui.Rect) {
			pt.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}, c.Theme().Accent, 0)
		})
	}
	var paneFocused bool
	box.Children(func() {
		v := terminal.View(c, p.term).Grow(1).Fill().Label(locales.MsgTerminal()+p.title).FocusBind(&tp.focus, p)
		paneFocused = v.FocusWithin()
		if paneFocused {
			tab.active = p
		}
	})
	if a.cfg.TermDimUnfocused && !paneFocused {
		box.Opacity(0.72)
	}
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
	for _, tab := range a.term.tabs {
		for _, p := range tab.layout.leaves(nil) {
			if p.term != nil {
				p.term.SetFont(a.terminalFont())
				p.term.SetCopyOnSelect(cos)
				p.term.SetMinimumContrast(float32(a.cfg.TermMinContrast))
				p.term.SetScrollMultiplier(scroll)
			}
		}
	}
}
