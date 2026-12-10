// INPUT: 导航栏状态。
// OUTPUT: 左侧与右侧工具窗口条（右侧常驻：顶部 Notifications）、导航切换，终端按钮的 Move To 右键菜单与在两侧条之间拖动（目标条上的占位槽与编辑区里落点的 DropArea，对齐 IntelliJ）。
// POS: 工具窗口条绘制。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	s "github.com/egoist/mygo/style"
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
// the editors' side as IntelliJ's: right of the left stripe's buttons,
// left of the right one's.
func stripeButton[A s.BoolValue](icon *ui.SVG, label, tip string, active A, right bool) ui.Element {
	pal := theme.Of()
	c := ui.Current()
	b := ui.ButtonBase().Key(label).KeepFocus().Label(label).Description(tip).Style(s.Width(24), s.Height(24), s.Align(s.Center), s.Justify(s.Center), s.Radius(5), s.TextColor(pal.Muted),
		s.Hover(s.Background(pal.Pill), s.TextColor(pal.Text)),
		s.When(active, s.Background(pal.ListSelectionInactive), s.TextColor(pal.Text), s.Hover(s.Background(pal.ListSelectionInactive))))
	b.Children(func() {
		ui.Icon(icon).Style(s.Width(16), s.Height(16))
	})
	// The tip shows once the pointer rests on the button, as a tooltip's,
	// and goes as it leaves or presses it.
	shown := ui.NewSignal(false)
	cancel := func() {}
	hide := func() {
		cancel()
		shown.Set(false)
	}
	b.OnHover(func(in bool) {
		hide()
		if in {
			cancel = c.After(ui.Untrack(c.Theme).TooltipDelay, func() { shown.Set(true) })
		}
	})
	b.OnPointer(func(ev ui.PointerEvent) {
		if ev.Kind == ui.PointerPress {
			hide()
		}
	})
	ui.OnCleanup(func() { cancel() })
	place := ui.Placement{Side: ui.SideRight, Offset: 6}
	if right {
		place.Side = ui.SideLeft
	}
	ui.Show(shown.Get, func() {
		ui.AttachTo(b, place, func(t ui.Element) {
			t.Style(s.Padding(5, 8), s.Radius(4), s.Background(pal.Popover), s.BorderWidth(1), s.BorderColor(pal.PopoverEdge))
			t.Children(func() { ui.Text(tip).Style(s.FontSize(widget.FontSize(12)), s.SingleLine(true)) })
		})
	})
	return b
}

// stripeWidth is the width of the tool window stripes.
const stripeWidth = 33

// stripeDrag is a stripe button dragged to the other stripe, which moves
// its tool window there, as IntelliJ's: only the Terminal's moves.
type stripeDrag struct{}

// stripeTarget is the stripe the Terminal's button is dragged over, to
// move the Terminal to.
type stripeTarget uint8

const (
	noStripe stripeTarget = iota
	leftStripe
	rightStripe
)

// terminalStripeButton shows or hides the Terminal tool window; its menu
// moves it, and so does dragging it to the other stripe, as IntelliJ's
// stripe buttons.
func (a *App) terminalStripeButton() {
	stripeButton(glyph.Prompt, "Show Terminal", locales.Terminal()+"  "+widget.KeyLabel("Alt+", "F12"), a.flag(func() bool { return a.term.open && a.term.view == panelTerminal }), a.cfg.TerminalRight).
		OnClick(a.do(a.toggleTerminal)).
		ContextMenu(a.terminalMoveTo).
		Drag(&stripeDrag{}).
		OnDragging(func(on bool) {
			if !on && a.term.dropTo != noStripe {
				a.do(func() { a.term.dropTo = noStripe })()
			}
		})
}

// terminalStripeSlot is the Terminal's place on a stripe: its button
// while the Terminal is on the stripe's side, and the slot it would take
// while its button is dragged over the stripe from the other one, as
// IntelliJ's.
func (a *App) terminalStripeSlot(right bool) {
	target := leftStripe
	if right {
		target = rightStripe
	}
	on(a, func() int {
		switch {
		case a.cfg.TerminalRight == right:
			return 1
		case a.term.dropTo == target:
			return 2
		}
		return 0
	}, func(k int) {
		switch k {
		case 1:
			a.terminalStripeButton()
		case 2:
			pal := theme.Of()
			ui.Box().Style(s.Width(24), s.Height(24), s.NoShrink(true), s.Radius(5), s.Background(pal.DropSlot), s.BorderWidth(1), s.BorderColor(pal.DropSlotEdge))
		}
	})
}

// stripe is a tool window stripe, taking the Terminal's button dropped
// on it from the other one.
func (a *App) stripe(key string, right bool, buttons func()) {
	pal := theme.Of()
	target := leftStripe
	if right {
		target = rightStripe
	}
	bar := ui.Column().Key(key).Style(s.Width(stripeWidth), s.NoShrink(true), s.Height(s.Fill), s.Padding(3, 0), s.Gap(8), s.Align(s.Center), s.Background(pal.Sidebar), s.BorderColor(pal.Hairline))
	if right {
		bar.Style(s.BorderWidth(0, 0, 0, 1))
	} else {
		bar.Style(s.BorderWidth(0, 1, 0, 0))
	}
	bar.OnDragOver(func(_ *stripeDrag, in bool) {
		switch {
		case in && a.cfg.TerminalRight != right:
			a.do(func() { a.term.dropTo = target })()
		case !in && a.term.dropTo == target:
			a.do(func() { a.term.dropTo = noStripe })()
		}
	})
	bar.OnDrop(func(_ *stripeDrag, _ ui.Point) {
		a.do(func() {
			a.term.dropTo = noStripe
			a.moveTerminal(right)
		})()
	})
	bar.Children(buttons)
}

// toolWindowDropArea washes, over area, the editors and the tool windows
// around them, where the Terminal would go as its button is dragged over
// the other stripe, as IntelliJ's: under the editors from the left
// stripe, at their right from the right one.
func (a *App) toolWindowDropArea(area ui.Element) {
	tp := &a.term
	area.DrawOver(func(p *ui.Painter, r ui.Rect) {
		switch tp.dropTo {
		case leftStripe:
			h := r.H * (100 - tp.pct) / 100
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - h, W: r.W, H: h}, theme.Of().DropArea, 0)
		case rightStripe:
			w, h := r.W*(100-tp.rightPct)/100, r.H
			if tp.log {
				h = r.H * tp.pct / 100
			}
			p.Fill(ui.Rect{X: r.X + r.W - w, Y: r.Y, W: w, H: h}, theme.Of().DropArea, 0)
		}
	})
	ui.Watch(func() stripeTarget { a.track(); return tp.dropTo }, func(_, _ stripeTarget) { area.Repaint() })
}

func (a *App) toolWindowBar() {
	pal := theme.Of()
	a.stripe("tool-windows", false, func() {
		nav := func(mode int, icon *ui.SVG, label, tip string) {
			stripeButton(icon, label, tip, a.flag(func() bool { return !a.sidebarOff && a.term.maximized == noToolWin && a.navigator == mode }), false).OnClick(a.do(func() { a.toggleNavigator(mode) }))
		}
		nav(navFiles, glyph.WelcomeFolder, "Show the Project Navigator", locales.NavigatorProject())
		nav(navGit, glyph.CommitToolWindow, "Show the Git Navigator", locales.MsgCommit())
		ui.Box().Style(s.Width(20), s.Height(1), s.Background(pal.Separator))
		stripeButton(glyph.MoreTools, locales.ToolMore(), locales.ToolMore(), false, false).Menu(func(m *ui.Menu) {
			m.Item(locales.ToolStructure()).OnClick(a.do(func() {
				a.toggleNavigator(navStructure)
			}))
			m.Item(locales.ProblemsList()).OnClick(a.do(func() {
				a.toggleNavigator(navProblems)
			}))
			m.Item(locales.TasksTitle()).OnClick(a.do(a.showTasks))
			m.Separator()
			m.Item(locales.FindFilesTitle()).OnClick(a.do(a.openFindPopup))
			m.Item(locales.MsgOutput()).OnClick(a.do(func() {
				a.openTerminalWindow(panelOutput)
			}))
			m.Item(locales.Settings()).OnClick(a.do(a.host.OpenSettings))
		})
		ui.Box().Style(s.Grow(1))
		a.terminalStripeSlot(false)
		a.usagesStripeButton()
		stripeButton(glyph.Git, locales.ToolGitLog(), locales.ToolGitLog(), a.flag(func() bool { return a.term.log }), false).OnClick(a.do(func() {
			if a.term.log {
				a.hideGitWindow()
			} else {
				a.showGitLogPanel()
			}
		}))
	})
}

// rightToolWindowBar is the right stripe, always there as IntelliJ's:
// Notifications at its top, then the Terminal's button when moved there.
func (a *App) rightToolWindowBar() {
	a.stripe("right-tool-windows", true, func() {
		a.notificationsStripeButton()
		a.terminalStripeSlot(true)
	})
}
