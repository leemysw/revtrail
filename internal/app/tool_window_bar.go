// INPUT: 导航栏状态。
// OUTPUT: 左侧与右侧工具窗口条（右侧常驻：顶部 Notifications）、导航切换，终端按钮的 Move To 右键菜单与在两侧条之间拖动。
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

// stripeWidth is the width of the tool window stripes.
const stripeWidth = 33

// stripeDrag is a stripe button dragged to the other stripe, which moves
// its tool window there, as IntelliJ's: only the Terminal's moves.
type stripeDrag struct{}

// terminalStripeButton shows or hides the Terminal tool window; its menu
// moves it, and so does dragging it to the other stripe, as IntelliJ's
// stripe buttons.
func (a *App) terminalStripeButton(c *ui.Context) {
	stripeButton(c, glyph.Prompt, "Show Terminal", locales.Terminal()+"  "+widget.KeyLabel("Alt+", "F12"), a.term.open && a.term.view == panelTerminal, a.cfg.TerminalRight).
		OnClick(a.toggleTerminal).
		ContextMenu(a.terminalMoveTo).
		Drag(&stripeDrag{})
}

// stripe is a tool window stripe, taking the Terminal's button dropped
// on it from the other one.
func (a *App) stripe(c *ui.Context, key string, right bool, buttons func()) {
	pal := theme.Of(c)
	bar := ui.Column(c.Key(key)).Width(stripeWidth).Shrink(0).FillHeight().Padding(3, 0).Gap(8).AlignItems(ui.Center).Background(pal.Sidebar).BorderColor(pal.Hairline)
	if right {
		bar.BorderWidth(0, 0, 0, 1)
	} else {
		bar.BorderWidth(0, 1, 0, 0)
	}
	if _, over := ui.DragOver[*stripeDrag](bar); over && a.cfg.TerminalRight != right {
		bar.Background(pal.DropZone)
	}
	if _, ok := ui.Drop[*stripeDrag](bar); ok {
		a.moveTerminal(right)
	}
	bar.Children(buttons)
}

func (a *App) toolWindowBar(c *ui.Context) {
	pal := theme.Of(c)
	a.stripe(c, "tool-windows", false, func() {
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

// rightToolWindowBar is the right stripe, always there as IntelliJ's:
// Notifications at its top, then the Terminal's button when moved there.
func (a *App) rightToolWindowBar(c *ui.Context) {
	a.stripe(c, "right-tool-windows", true, func() {
		a.notificationsStripeButton(c)
		if a.cfg.TerminalRight {
			a.terminalStripeButton(c)
		}
	})
}
