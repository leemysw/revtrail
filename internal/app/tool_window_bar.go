// INPUT: 导航栏状态。
// OUTPUT: 左侧与右侧工具窗口条、导航切换，以及终端按钮的 Move To 右键菜单。
// POS: 工具窗口条绘制。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

func (a *App) toggleNavigator(mode int) {
	shown := !a.sidebarOff && a.term.maximized == noToolWin && a.navigator == mode
	a.sidebarOff = shown
	a.navigator = mode
	if !shown {
		a.term.maximized = noToolWin
		if mode == navGit {
			a.showCommitNavigator()
		}
	}
	a.saveConfigSoon()
}

// stripeButton is a tool window's button on a stripe, its tooltip on
// the editors' side.
func stripeButton(c *ui.Context, icon *ui.SVG, label, tip string, active, right bool) ui.Element {
	pal := theme.Of(c)
	b := ui.ButtonBase(c.Key(label)).Size(24, 24).Center().KeepFocus().Radius(5).Label(label)
	tint := pal.Muted
	if active {
		b.Background(pal.ListSelectionInactive)
		tint = pal.Text
	} else if b.Hovered() {
		b.Background(pal.Pill)
		tint = pal.Text
	}
	b.Children(func() { ui.Icon(c, icon).Size(16, 16).TextColor(tint) })
	ui.TooltipBase(c, b, func(t ui.Element) {
		if right {
			t.AttachTo(b, ui.AnchorLeft, ui.AnchorRight).Margin(0, 6, 0, 0)
		} else {
			t.AttachTo(b, ui.AnchorRight, ui.AnchorLeft).Margin(0, 0, 0, 6)
		}
		t.Padding(5, 8).Radius(4).Background(pal.Popover).Border(1, pal.PopoverEdge).Children(func() { ui.Text(c, tip).FontSize(widget.FontSize(c, 12)).SingleLine() })
	})
	return b
}

// terminalStripeButton shows or hides the Terminal tool window; its menu
// moves it, as IntelliJ's stripe buttons'.
func (a *App) terminalStripeButton(c *ui.Context) {
	stripeButton(c, glyph.Prompt, "Show Terminal", locales.Terminal()+"  "+widget.KeyLabel("Alt+", "F12"), a.term.open && a.term.view == panelTerminal, a.cfg.TerminalRight).
		OnClick(a.toggleTerminal).
		ContextMenu(a.terminalMoveTo)
}

func (a *App) toolWindowBar(c *ui.Context) {
	pal := theme.Of(c)
	ui.Column(c.Key("tool-windows")).Width(33).Shrink(0).FillHeight().Padding(3, 0).Gap(8).AlignItems(ui.Center).Background(pal.Sidebar).BorderWidth(0, 1, 0, 0).BorderColor(pal.Hairline).Children(func() {
		button := func(icon *ui.SVG, label, tip string, active bool) ui.Element {
			return stripeButton(c, icon, label, tip, active, false)
		}
		nav := func(mode int, icon *ui.SVG, label, tip string) {
			button(icon, label, tip, !a.sidebarOff && a.term.maximized == noToolWin && a.navigator == mode).OnClick(func() { a.toggleNavigator(mode) })
		}
		nav(navFiles, glyph.WelcomeFolder, "Show the Project Navigator", locales.NavigatorProject())
		nav(navGit, glyph.CommitToolWindow, "Show the Git Navigator", locales.MsgCommit())
		ui.Box(c).Size(20, 1).Background(pal.Separator)
		button(glyph.MoreTools, locales.ToolMore(), locales.ToolMore(), false).Menu(func(m *ui.Menu) {
			if m.Item(locales.ToolStructure()).Chosen() {
				a.toggleNavigator(navStructure)
			}
			if m.Item(locales.ProblemsList()).Chosen() {
				a.toggleNavigator(navProblems)
			}
			if m.Item(locales.TasksTitle()).Chosen() {
				a.showTasks()
			}
			m.Separator()
			if m.Item(locales.FindFilesTitle()).Chosen() {
				a.openFindPopup()
			}
			if m.Item(locales.MsgOutput()).Chosen() {
				a.openTerminalWindow(panelOutput)
			}
			if m.Item(locales.Settings()).Chosen() {
				a.host.OpenSettings()
			}
		})
		ui.Box(c).Grow(1)
		if !a.cfg.TerminalRight {
			a.terminalStripeButton(c)
		}
		button(glyph.Git, locales.ToolGitLog(), locales.ToolGitLog(), a.term.log).OnClick(func() {
			if a.term.log {
				a.hideGitWindow()
			} else {
				a.showGitLogPanel()
			}
		})
	})
}

// rightToolWindowBar is the right stripe, there while a tool window is
// on the right: the Terminal's, moved there.
func (a *App) rightToolWindowBar(c *ui.Context) {
	if !a.cfg.TerminalRight {
		return
	}
	pal := theme.Of(c)
	ui.Column(c.Key("right-tool-windows")).Width(33).Shrink(0).FillHeight().Padding(3, 0).Gap(8).AlignItems(ui.Center).Background(pal.Sidebar).BorderWidth(0, 0, 0, 1).BorderColor(pal.Hairline).Children(func() {
		a.terminalStripeButton(c)
	})
}
