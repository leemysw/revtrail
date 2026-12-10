// INPUT: platform 的 AppKit 项目标签桥接函数。
// OUTPUT: 项目窗口合并为原生标签（标题只写项目名）、项目标签栏、Window 菜单与红绿灯的位置。
// POS: macOS 项目标签的界面与菜单装配。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/platform"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

func configureProjectTab(w *mygo.Window) { platform.ConfigureProjectTab(w) }

func placeTrafficLights(w *mygo.Window) bool {
	return platform.PlaceTrafficLights(w, toolbarHeight, trafficLightX, trafficLightPitch, trafficLightSize)
}

func projectTabMembers(w *mygo.Window) (members []uintptr, selected uintptr) {
	return platform.ProjectTabMembers(w)
}

func joinProjectTab(parent, child *mygo.Window) { platform.JoinProjectTab(parent, child) }

// projectTabDrag is a project tab being dragged.
type projectTabDrag struct {
	id uintptr
	i  int
}

// projectTabBar is the window's project tabs, IntelliJ's in place of the
// system's: the system changes the tab group, so the bar reads it as the
// app's state changes and every so often.
func (a *App) projectTabBar() {
	h, ok := a.host.(*windowHost)
	if !ok {
		return
	}
	c := ui.Current()
	var tabs []platform.ProjectTabInfo
	var active int
	key := ui.NewSignal("")
	read := func() {
		next, sel := []platform.ProjectTabInfo(nil), 0
		if a.root != "" {
			title := filepath.Base(a.root) // the project alone: the tab strip below names the file
			if title != h.tabs.title {
				platform.SetProjectTabTitle(h.win, title)
				h.tabs.title = title
			}
			next, sel = platform.ProjectTabGroupInfo(h.win)
			if len(next) != h.tabs.count {
				h.tabs.count = len(next)
				h.RefreshMenu()
			}
			platform.HideSystemProjectTabs(h.win)
		}
		if len(next) < 2 {
			next, sel = nil, 0
		}
		tabs, active = next, sel
		k := fmt.Sprint(sel)
		for _, t := range next {
			k += fmt.Sprintf("\x00%d\x00%s", t.Handle, t.Title)
		}
		key.Set(k)
	}
	a.sync(read)
	var cancel func()
	var poll func()
	poll = func() {
		read()
		cancel = c.After(500*time.Millisecond, poll)
	}
	cancel = c.After(500*time.Millisecond, poll)
	ui.OnCleanup(func() { cancel() })
	ui.DynamicOn(key.Get, func(string) {
		if len(tabs) > 0 {
			a.projectTabs(h, tabs, active)
		}
	})
}

func (a *App) projectTabs(h *windowHost, tabs []platform.ProjectTabInfo, active int) {
	pal := theme.Of()
	count := len(tabs)
	bar := ui.Row().Style(s.Width(s.Fill), s.Height(editorTabBarHeight), s.NoShrink(true), s.Align(s.Stretch), s.Background(pal.ProjectTabBar), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0))
	bar.OnDrop(func(d projectTabDrag, at ui.Point) {
		x, _, _ := bar.WindowToLocal(at.X, at.Y)
		width := bar.LayoutBounds().W
		if width <= 0 {
			return
		}
		target := min(max(int(x/width*float32(count)), 0), count-1)
		if target != d.i {
			targetID := tabs[target].Handle
			before := target < d.i
			h.win.Update(func() { platform.ReorderProjectTab(h.win, d.id, targetID, before) })
		}
	})
	bar.Children(func() {
		for i, info := range tabs {
			id := info.Handle
			label := info.Title
			hovered := ui.NewSignal(false)
			tab := ui.ButtonBase().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Overflow(s.Clip), s.Padding(0, 22), s.Align(s.Center), s.Justify(s.Center)).KeepFocus().Label(label)
			tint := pal.Muted
			if i == active {
				tab.Style(s.Background(pal.Toolbar))
				tint = pal.Text
			} else {
				// IntelliJ's: only a tab not chosen lights up under the pointer,
				// and a line parts two tabs not chosen.
				tab.Style(s.Hover(s.Background(pal.ProjectTabHover)))
				if i+1 < count && i+1 != active {
					tab.Style(s.BorderColor(pal.ProjectTabSeparator), s.BorderWidth(0, 1, 0, 0))
				}
			}
			tab.OnHover(hovered.Set)
			tab.Children(func() {
				ui.Text(label).Style(s.TextColor(tint), s.FontSize(widget.FontSize(12)), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1)).TooltipTruncated()
				ui.Show(hovered.Get, func() {
					// IntelliJ's close sits at the tab's start, shown under the pointer.
					close := ui.ButtonBase().Style(s.Position(s.Absolute), s.Left(6), s.Top((editorTabBarHeight-16)/2), s.Width(16), s.Height(16), s.Radius(8), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(pal.Pill))).KeepFocus().Label(locales.MsgClose() + label)
					close.Children(func() { glyph.Draw(glyph.CloseSmall, 16, pal.Muted) })
					close.OnClick(func() { h.win.Update(func() { platform.CloseProjectTab(id) }) })
				})
			})
			tab.OnClick(func() { h.win.Update(func() { platform.SelectProjectTab(h.win, id) }) })
			// Dragged out of the bar, a tab becomes a window of its own.
			tab.Drag(projectTabDrag{id, i}).OnDragMissed(func(at ui.Point) {
				x, y, _ := bar.WindowToLocal(at.X, at.Y)
				if y < -4 || y > editorTabBarHeight+4 || x < 0 || x > bar.LayoutBounds().W {
					h.win.Update(func() { platform.DetachProjectTab(h.win, id) })
				}
			})
		}
	})
}

func projectWindowMenu(current *projectWindow, projects []*projectWindow) *mygo.MenuItem {
	w := current.win.(*mygo.Window)
	canMerge := false
	for _, p := range projects {
		if p != current && p.app.root != "" && !platform.SameProjectTabGroup(w, p.win.(*mygo.Window)) {
			canMerge = true
			break
		}
	}
	return &mygo.MenuItem{Role: mygo.RoleWindowMenu, Submenu: []*mygo.MenuItem{
		{Role: mygo.RoleMinimize}, {Role: mygo.RoleZoom}, mygo.Separator(),
		{Label: locales.MergeProjectWindows(), Disabled: current.app.root == "" || !canMerge, Click: func(*mygo.MenuItem, *mygo.Window) {
			for _, p := range projects {
				if p != current && p.app.root != "" && !p.win.IsDestroyed() {
					joinProjectTab(w, p.win.(*mygo.Window))
				}
			}
			w.Focus()
		}}, mygo.Separator(), {Role: mygo.RoleFront},
	}}
}
