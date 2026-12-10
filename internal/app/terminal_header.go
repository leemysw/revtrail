// INPUT: config 终端配置与 SSH 会话，终端的标签组。
// OUTPUT: 终端各标签组的标签条（标签可拖动，左上那组带标题、右上那组带工具窗口操作）：配置切换、SSH 连接对话框。
// POS: 终端面板顶栏。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/config"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

type termProfile struct {
	name string
	cmd  []string
}

type termDialog struct {
	tab        *termTab // nil for a new SSH connection
	text, port string
}

func terminalProfiles(configured string) (shells, agents []termProfile) {
	names := []string{"bash", "zsh", "fish", "sh"}
	if runtime.GOOS == "windows" {
		names = []string{"pwsh", "powershell", "cmd"}
	}
	seen := map[string]bool{}
	for _, sh := range append(names, os.Getenv("SHELL"), configured) {
		path, err := exec.LookPath(sh)
		if err != nil || !filepath.IsAbs(path) || seen[path] {
			continue
		}
		seen[path] = true
		shells = append(shells, termProfile{filepath.Base(path), []string{path}})
	}
	for _, tool := range []struct{ name, bin string }{{"Claude Code", "claude"}, {"Codex CLI", "codex"}, {"GitHub Copilot CLI", "copilot"}} {
		if path, err := exec.LookPath(tool.bin); err == nil && filepath.IsAbs(path) {
			agents = append(agents, termProfile{tool.name, []string{path}})
		}
	}
	return
}

func (a *App) selectTerminal(t *termTab) {
	tp := &a.term
	if g := tp.groupOf(t); g != nil {
		g.active, tp.group = t, g
	}
	tp.view, tp.focus = panelTerminal, t.pane
	a.focusEditor = nil
}

// cycleTerminal selects the next tab of the group last used, or the
// previous one.
func (a *App) cycleTerminal(step int) {
	g := a.term.group
	if g == nil {
		return
	}
	if n := len(g.tabs); n > 0 {
		a.selectTerminal(g.tabs[(slices.Index(g.tabs, g.active)+step+n)%n])
	}
}

// terminalHeader is the tab bar of a group of the Terminal's, group's,
// with New Terminal and the profiles adding to it; the one titled has
// the tool window's title, the one acting its actions, as IntelliJ's
// split terminal.
func (a *App) terminalHeader(group func() *termGroup, titled, acting func() bool) {
	tp := &a.term
	if tp.profiles == nil {
		tp.profiles, tp.agents = terminalProfiles(a.cfg.TermShell)
		tp.agent = min(tp.agent, max(0, len(tp.agents)-1))
		if tp.profiles == nil {
			tp.profiles = []termProfile{}
		}
	}
	pal := theme.Of()
	// in runs fn for the group, as where a new terminal goes.
	in := func(fn func()) func() {
		return a.do(func() {
			if g := group(); g != nil {
				tp.group = g
			}
			fn()
		})
	}
	ui.Row().Style(style.Width(style.Fill), style.Height(editorTabBarHeight), style.NoShrink(true), style.Padding(0, 6), style.Gap(toolWindowActionGap), style.Background(pal.TabBar), style.BorderColor(pal.Hairline), style.Align(style.Center), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		a.when(titled, func() {
			ui.Text(a.text(func() string {
				switch tp.view {
				case panelOutput:
					return locales.MsgOutput()
				case panelTasks:
					return locales.TasksTitle()
				}
				return locales.Terminal()
			})).Style(style.FontWeight(style.Bold), style.FontSize(widget.FontSize(12)), style.Padding(0, 6), style.SingleLine(true), style.NoShrink(true))
		})
		a.when(func() bool { g := group(); return g != nil && len(g.tabs) > 0 }, func() {
			ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Height(editorTabBarHeight), style.Shrink(1), style.MinWidth(0)).Children(func() {
				ui.Row().Style(style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
					on(a, group, func(g *termGroup) {
						if g != nil {
							a.terminalTabs(g)
						}
					})
				})
			})
		})
		toolWindowAction(glyph.Plus, locales.CommandNewTerminal(), locales.CommandNewTerminal(), 0, false).OnClick(in(a.newTerminalTab))
		toolWindowAction(glyph.Restore, locales.TermProfiles(), locales.TermProfiles(), 0, false).Menu(func(m *ui.Menu) {
			for _, p := range tp.profiles {
				m.Item(p.name).OnClick(in(func() {
					a.startTerminal(p)
				}))
			}
			m.Separator()
			m.Item(locales.TermSSH()).OnClick(in(func() {
				tp.dialog = &termDialog{}
			}))
			for _, s := range a.cfg.TerminalSSH {
				m.Item(sshLabel(s)).OnClick(in(func() {
					a.startSSH(s)
				}))
			}
			if len(tp.agents) > 0 {
				m.Separator()
			}
			for i, p := range tp.agents {
				m.Item(p.name).OnClick(in(func() {
					tp.agent = i
					a.startTerminal(p)
				}))
			}
			m.Separator()
			m.Item(locales.Settings()).OnClick(a.do(func() {
				a.openTerminalSettings()
			}))
		})
		a.when(acting, func() { a.terminalActions(in) })
	})
}

// terminalActions are the Terminal tool window's actions at the right of
// its top right tab bar: the agent to start, its options and Hide.
func (a *App) terminalActions(in func(func()) func()) {
	tp := &a.term
	ui.Box().Style(style.Grow(1))
	if len(tp.agents) > 0 {
		name := a.text(func() string { return tp.agents[tp.agent].name })
		b := ui.ButtonBase().Label(name).TooltipTruncated().KeepFocus().Style(style.Padding(2, 5))
		b.Children(func() { ui.Text(name).Style(style.FontSize(widget.FontSize(12)), style.SingleLine(true)) })
		b.OnClick(in(func() { a.startTerminal(tp.agents[tp.agent]) }))
		toolWindowAction(glyph.Restore, locales.TermAgents(), locales.TermAgents(), 0, false).Menu(func(m *ui.Menu) {
			for i, p := range tp.agents {
				m.Item(p.name).Checked(i == tp.agent).OnClick(in(func() {
					tp.agent = i
					a.startTerminal(p)
				}))
			}
		})
	}
	toolWindowAction(glyph.MoreTools, locales.TermMore(), locales.TermMore(), 0, false).Menu(func(m *ui.Menu) {
		if t := tp.current(); tp.view == panelTerminal && t != nil {
			a.terminalTabActions(m, t)
			m.Separator()
		}
		m.Item(locales.MsgOutput()).OnClick(a.do(func() {
			a.openTerminalWindow(panelOutput)
		}))
		m.Item(locales.TasksTitle()).OnClick(a.do(func() {
			a.showTasks()
		}))
		m.Separator()
		a.terminalMoveTo(m)
		maxTitle := locales.TermMaximize()
		if tp.maximized == terminalWin {
			maxTitle = locales.TermRestore()
		}
		m.Item(maxTitle).OnClick(a.do(func() {
			tp.toggleMaximized(terminalWin)
		}))
		m.Item(locales.Settings()).OnClick(a.do(func() {
			a.openTerminalSettings()
		}))
	})
	toolWindowAction(glyph.Minus, locales.TermHide(), locales.TermHide(), 0, false).OnClick(a.do(a.hideTerminal))
}

// terminalTabs are the tabs of g, the active one underlined, in the
// accent while its terminal has the keyboard, and scrolled to as it
// becomes active. A tab drags to another group, or beside one
// (terminal_groups.go).
func (a *App) terminalTabs(g *termGroup) {
	tp := &a.term
	pal := theme.Of()
	// The rows stay as the tabs change, kept by their tab: a tab
	// dragged is not made anew under the pointer.
	ui.For(func() []*termTab { a.track(); return slices.Clone(g.tabs) }, func(t *termTab) *termTab { return t }, func(tab *termTab) {
		active := func() bool { a.track(); return tp.view == panelTerminal && g.active == tab }
		lit := func() bool { return active() && tp.focused && tp.group == g }
		name := a.text(func() string { return tab.name })
		tabRow := ui.Row().Style(style.Padding(0, 6), style.Gap(3), style.Align(style.Center), style.Background(pal.TabBar),
			style.When(active, style.BorderWidth(0, 0, 2, 0), style.BorderColor(pal.TabIndicatorInactive)),
			style.When(lit, style.BorderColor(pal.TabIndicator)))
		ui.Watch(active, func(on, _ bool) {
			if on {
				tabRow.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
		})
		hovered := ui.NewSignal(false)
		tabRow.OnHover(hovered.Set)
		tabRow.ContextMenu(func(m *ui.Menu) { a.terminalTabActions(m, tab) })
		tabRow.Drag(&termTabDrag{tab: tab})
		tabRow.Children(func() {
			b := ui.ButtonBase().KeepFocus().Label(name).Tooltip(a.text(func() string { return tab.pane.title })).Style(style.Padding(1, 3))
			b.Children(func() {
				ui.Text(name).Style(style.FontSize(widget.FontSize(12)), style.MaxWidth(120), style.SingleLine(true))
			})
			b.OnClick(a.do(func() { a.selectTerminal(tab) }))
			ui.Show(func() bool { return active() || hovered.Get() }, func() {
				toolWindowAction(glyph.Close, locales.CommandCloseTab()+" "+tab.name, locales.CommandCloseTab(), 0, false).OnClick(a.do(func() { a.closeTermTab(tab) }))
			})
		})
	})
}

func (a *App) terminalTabActions(m *ui.Menu, tab *termTab) {
	m.Item(locales.TermRename()).OnClick(a.do(func() {
		a.term.dialog = &termDialog{tab: tab, text: tab.name}
	}))
	m.Item(locales.TermSplitRight()).OnClick(a.do(func() {
		a.selectTerminal(tab)
		a.splitTerminal(termRight)
	}))
	m.Item(locales.TermSplitDown()).OnClick(a.do(func() {
		a.selectTerminal(tab)
		a.splitTerminal(termDown)
	}))
	m.Item(locales.TermClear()).OnClick(a.do(func() {
		tab.pane.term.ClearScreen()
		tab.pane.term.ClearScrollback()
	}))
	m.Item(locales.CommandCloseTab()).OnClick(a.do(func() {
		a.closeTermTab(tab)
	}))
}

func (a *App) openTerminalSettings() {
	a.host.OpenSettings()
	a.settingsGo("terminal")
	a.host.RefreshSettings()
}

func sshLabel(s config.SSHSession) string {
	if s.Port != "" {
		return fmt.Sprintf("%s:%s", s.Destination, s.Port)
	}
	return s.Destination
}

var sshName = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9._-]*$`)

func sshDestinationValid(dest string) bool {
	user, host, hasUser := strings.Cut(dest, "@")
	if !hasUser {
		host = dest
	} else if !sshName.MatchString(user) {
		return false
	}
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		return net.ParseIP(host[1:len(host)-1]) != nil
	}
	return sshName.MatchString(host) || net.ParseIP(host) != nil
}

func (a *App) startSSH(s config.SSHSession) {
	args := []string{"ssh"}
	if s.Port != "" {
		args = append(args, "-p", s.Port)
	}
	args = append(args, "--", s.Destination)
	a.startTerminal(termProfile{sshLabel(s), args})
	recent := slices.DeleteFunc(a.cfg.TerminalSSH, func(old config.SSHSession) bool { return s == old })
	a.cfg.TerminalSSH = slices.Insert(recent[:min(len(recent), 11)], 0, s)
	a.saveConfigSoon()
}

func (a *App) terminalDialog() {
	d := a.term.dialog
	open := bindFunc(a, func() bool { return a.term.dialog == d }, func(v bool) {
		if !v {
			a.term.dialog = nil
		}
	})
	ui.DialogBase(open, func(back, panel ui.Element) {
		back.Style(style.Background(theme.Shade(.14)))
		panel.Style(style.Width(350), style.Padding(14), style.Radius(8), style.Background(theme.Of().Popover), style.BorderWidth(1), style.BorderColor(theme.Of().PopoverEdge))
		ui.Column().Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
			title, label, action := locales.TermSSH(), locales.TermDestination(), locales.TermConnect()
			if d.tab != nil {
				title, label, action = locales.TermRename(), locales.TermRename(), locales.MsgRename()
			}
			valid := func() bool {
				text := strings.TrimSpace(d.text)
				if d.tab != nil {
					return text != ""
				}
				n, err := strconv.Atoi(d.port)
				return sshDestinationValid(text) && (d.port == "" || err == nil && n > 0 && n <= 65535)
			}
			submit := a.do(func() {
				if !valid() {
					return
				}
				text := strings.TrimSpace(d.text)
				if d.tab != nil {
					d.tab.name = text
				} else {
					a.startSSH(config.SSHSession{Destination: text, Port: d.port})
				}
				a.term.dialog = nil
			})
			ui.Text(title).Style(style.FontWeight(style.Bold))
			field := ui.TextInput(bind(a, &d.text, nil)).Placeholder(label)
			field.OnSubmit(submit)
			field.Style(style.Width(style.Fill)).Label(label).AutoFocus()
			if d.tab == nil {
				port := ui.TextInput(bind(a, &d.port, nil)).Placeholder(locales.TermPort())
				port.OnSubmit(submit)
				port.Style(style.Width(style.Fill)).Label(locales.TermPort())
			}
			ui.Row().Style(style.Align(style.Stretch), style.Width(style.Fill), style.Gap(6)).Children(func() {
				ui.Box().Style(style.Grow(1))
				ui.Button(locales.Cancel()).OnClick(a.do(func() {
					a.term.dialog = nil
				}))
				ui.PrimaryButton(action).Disabled(a.flag(func() bool { return !valid() })).OnClick(submit)
			})
		})
	})
}
