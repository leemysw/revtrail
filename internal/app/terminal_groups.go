// INPUT: 终端标签（terminal.go）与 mygo 拖放。
// OUTPUT: 终端的标签组，对齐 IntelliJ 的终端分屏：Split Right / Split Down 在当前组旁新开一组，把标签拖到某组的边上分出新组、拖到中间或标签条上并入该组（拖动时以 DropArea 标出落点），组空了就合拢；每组一条标签条，左上那组带标题，右上那组带工具窗口操作。
// POS: Terminal 工具窗口的分屏与标签拖放。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// termGroup is a group of the Terminal's tabs, which IntelliJ's terminal
// splits into: each with its tab bar, beside or under the others.
type termGroup struct {
	tabs   []*termTab
	active *termTab
}

// termLayout splits the Terminal between its groups: a leaf is a group,
// a node two halves side by side, or one below the other.
type termLayout struct {
	group         *termGroup
	first, second *termLayout
	below         bool
	pct           float32
}

func (n *termLayout) node(g *termGroup) *termLayout {
	if n == nil {
		return nil
	}
	if n.group != nil {
		if n.group == g {
			return n
		}
		return nil
	}
	if v := n.first.node(g); v != nil {
		return v
	}
	return n.second.node(g)
}

func (n *termLayout) leaves(out []*termGroup) []*termGroup {
	if n == nil {
		return out
	}
	if n.group != nil {
		return append(out, n.group)
	}
	return n.second.leaves(n.first.leaves(out))
}

func (n *termLayout) remove(g *termGroup) *termLayout {
	if n.group == g {
		return nil
	}
	if n.group != nil {
		return n
	}
	n.first = n.first.remove(g)
	n.second = n.second.remove(g)
	if n.first == nil {
		return n.second
	}
	if n.second == nil {
		return n.first
	}
	return n
}

// shape names the groups and the way they split, which the view follows.
func (n *termLayout) shape() string {
	if n == nil {
		return ""
	}
	if n.group != nil {
		return fmt.Sprintf("%p", n.group)
	}
	return fmt.Sprintf("(%p %t %s %s)", n, n.below, n.first.shape(), n.second.shape())
}

// titled is the group at the top left, whose tab bar has the tool
// window's title; acting the one at the top right, which has its actions.
func (n *termLayout) titled() *termGroup {
	for n.group == nil {
		n = n.first
	}
	return n.group
}

func (n *termLayout) acting() *termGroup {
	for n.group == nil {
		if n.below {
			n = n.first
		} else {
			n = n.second
		}
	}
	return n.group
}

func (tp *termPanel) groups() []*termGroup { return tp.layout.leaves(nil) }

// tabs are the Terminal's tabs, group by group.
func (tp *termPanel) tabs() []*termTab {
	var out []*termTab
	for _, g := range tp.groups() {
		out = append(out, g.tabs...)
	}
	return out
}

// current is the active tab of the group last used.
func (tp *termPanel) current() *termTab {
	if tp.group == nil {
		return nil
	}
	return tp.group.active
}

func (tp *termPanel) groupOf(t *termTab) *termGroup {
	for _, g := range tp.groups() {
		if slices.Contains(g.tabs, t) {
			return g
		}
	}
	return nil
}

func (tp *termPanel) tabOf(p *termPane) *termTab {
	for _, t := range tp.tabs() {
		if t.pane == p {
			return t
		}
	}
	return nil
}

// termSide is where a tab goes as it is dropped on a group: into it, or
// beside it in a group of its own.
type termSide uint8

const (
	termNowhere termSide = iota
	termInto
	termLeft
	termRight
	termUp
	termDown
)

// placeTab puts tab, in no group, into g or beside it, and makes it the
// tab of the group last used.
func (tp *termPanel) placeTab(tab *termTab, g *termGroup, side termSide) {
	if tp.layout == nil {
		g := &termGroup{tabs: []*termTab{tab}, active: tab}
		tp.layout, tp.group = &termLayout{group: g}, g
		return
	}
	n := tp.layout.node(g)
	if n == nil {
		g, side = tp.groups()[0], termInto
		n = tp.layout.node(g)
	}
	if side == termInto {
		g.tabs = append(g.tabs, tab)
		g.active, tp.group = tab, g
		return
	}
	ng := &termGroup{tabs: []*termTab{tab}, active: tab}
	old := *n
	first, second := &old, &termLayout{group: ng}
	if side == termLeft || side == termUp {
		first, second = second, first
	}
	*n = termLayout{first: first, second: second, below: side == termUp || side == termDown, pct: 50}
	tp.group = ng
}

// takeTab takes tab out of its group, which goes once empty, its place
// to the group beside it.
func (tp *termPanel) takeTab(tab *termTab) {
	g := tp.groupOf(tab)
	if g == nil {
		return
	}
	i := slices.Index(g.tabs, tab)
	g.tabs = slices.Delete(g.tabs, i, i+1)
	if len(g.tabs) > 0 {
		if g.active == tab {
			g.active = g.tabs[min(i, len(g.tabs)-1)]
		}
		return
	}
	at := slices.Index(tp.groups(), g)
	tp.layout = tp.layout.remove(g)
	if tp.group == g {
		tp.group = nil
		if gs := tp.groups(); len(gs) > 0 {
			tp.group = gs[min(at, len(gs)-1)]
		}
	}
}

// splitTerminal opens a terminal beside the current one's group, as
// IntelliJ's Split Right and Split Down: running what it runs, where it
// is.
func (a *App) splitTerminal(side termSide) {
	tp := &a.term
	old := tp.current()
	if old == nil {
		a.newTerminalTab()
		return
	}
	dir := old.pane.dir
	if cwd := old.pane.term.Dir(); filepath.IsAbs(cwd) && (len(old.pane.command) == 0 || old.pane.command[0] != "ssh") {
		dir = cwd
	}
	a.openTerminal(termProfile{old.base, old.pane.command}, dir, tp.group, side)
}

// termTabDrag is a terminal tab dragged to another place: into a group,
// or beside one.
type termTabDrag struct{ tab *termTab }

// moveTermTab puts tab, dropped on g, at side of it.
func (a *App) moveTermTab(tab *termTab, g *termGroup, side termSide) {
	tp := &a.term
	from := tp.groupOf(tab)
	if from == nil || tp.layout.node(g) == nil || side == termNowhere || from == g && (side == termInto || len(g.tabs) == 1) {
		return
	}
	tp.takeTab(tab)
	tp.placeTab(tab, g, side)
	tp.view, tp.focus = panelTerminal, tab.pane
	a.focusEditor = nil
}

// dropSide is where tab dropped at at on g, which shows in r, would go:
// beside it near one of its terminal's edges, else into it, as on its
// tab bar; nowhere where it would stay as it is.
func (tp *termPanel) dropSide(tab *termTab, g *termGroup, r ui.Rect, at ui.Point) termSide {
	side := termInto
	if c := (ui.Rect{X: r.X, Y: r.Y + editorTabBarHeight, W: r.W, H: r.H - editorTabBarHeight}); at.Y >= c.Y && c.W > 0 && c.H > 0 {
		x, y := (at.X-c.X)/c.W, (at.Y-c.Y)/c.H
		dx, dy := min(x, 1-x), min(y, 1-y)
		switch {
		case min(dx, dy) > 0.3:
		case dx <= dy && x < 0.5:
			side = termLeft
		case dx <= dy:
			side = termRight
		case y < 0.5:
			side = termUp
		default:
			side = termDown
		}
	}
	if from := tp.groupOf(tab); from == nil || from == g && (side == termInto || len(g.tabs) == 1) {
		return termNowhere
	}
	return side
}

// dropArea is the part of r a tab dropped at side would take.
func dropArea(r ui.Rect, side termSide) ui.Rect {
	switch side {
	case termLeft:
		r.W /= 2
	case termRight:
		r.W /= 2
		r.X += r.W
	case termUp:
		r.H /= 2
	case termDown:
		r.H /= 2
		r.Y += r.H
	}
	return r
}

// termGroups lays the Terminal's groups out as n splits them.
func (a *App) termGroups(n *termLayout) {
	if n.group != nil {
		a.termGroupView(n.group)
		return
	}
	split := ui.SplitPercent
	if n.below {
		split = ui.SplitVerticalPercent
	}
	widget.SplitPanes(split, bind(a, &n.pct, nil), func() { a.termGroups(n.first) }, func() { a.termGroups(n.second) }).Style(style.Width(style.Fill), style.Height(style.Fill))
}

// termGroupView is a group: its tab bar over its active tab's terminal.
// A tab dragged over it washes where it would go.
func (a *App) termGroupView(g *termGroup) {
	tp := &a.term
	drop := ui.NewSignal(termNowhere)
	box := ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill), style.MinWidth(0), style.MinHeight(0))
	side := func(d *termTabDrag, at ui.Point) termSide { return tp.dropSide(d.tab, g, box.Bounds(), at) }
	box.OnDragMove(func(d *termTabDrag, at ui.Point) { drop.Set(side(d, at)) })
	box.OnDragOver(func(_ *termTabDrag, over bool) {
		if !over {
			drop.Set(termNowhere)
		}
	})
	box.OnDrop(func(d *termTabDrag, at ui.Point) {
		to := side(d, at)
		drop.Set(termNowhere)
		a.do(func() { a.moveTermTab(d.tab, g, to) })()
	})
	box.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if to := ui.Untrack(drop.Get); to != termNowhere {
			p.Fill(dropArea(r, to), theme.Of().DropArea, 0)
		}
	})
	ui.Watch(drop.Get, func(_, _ termSide) { box.Repaint() })
	box.Children(func() {
		a.terminalHeader(func() *termGroup { return g },
			func() bool { return tp.layout != nil && tp.layout.titled() == g },
			func() bool { return tp.layout != nil && tp.layout.acting() == g })
		on(a, func() *termTab { return g.active }, func(t *termTab) {
			if t != nil {
				a.termTabView(g, t)
			}
		})
	})
}

// termTabView is a tab's terminal, with its find bar.
func (a *App) termTabView(g *termGroup, tab *termTab) {
	tp := &a.term
	p := tab.pane
	box := ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0))
	var v ui.Element
	box.Children(func() {
		focus := bindFunc(a, func() *termPane { return tp.focus }, func(f *termPane) { tp.focus = f })
		v = terminal.View(p.term).Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill)).Label(locales.MsgTerminal()+tab.name).FocusBind(focus, p)
		a.termFindBar(p)
	})
	ui.Watch(v.FocusWithin, func(focused, _ bool) {
		if focused && (tp.group != g || g.active != tab) {
			a.do(func() { tp.group, g.active = g, tab })()
		}
	})
	box.Style(style.Opacity(func() float32 {
		a.track()
		if a.cfg.TermDimUnfocused && !v.FocusWithin() {
			return 0.72
		}
		return 1
	}))
}

// uniqueTermName is name, numbered as IntelliJ's "Local (2)" when a tab
// has it already.
func (tp *termPanel) uniqueTermName(name string) string {
	taken := func(n string) bool {
		return slices.ContainsFunc(tp.tabs(), func(t *termTab) bool { return strings.EqualFold(t.name, n) })
	}
	out := name
	for i := 2; taken(out); i++ {
		out = fmt.Sprintf("%s (%d)", name, i)
	}
	return out
}
