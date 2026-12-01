// INPUT: platform 的 AppKit 项目标签桥接函数。
// OUTPUT: 项目窗口合并为原生标签（标题只写项目名）、项目标签栏、Window 菜单与红绿灯的位置。
// POS: macOS 项目标签的界面与菜单装配。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"path/filepath"

	"github.com/egoist/mygo"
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

func (a *App) projectTabBar(c *ui.Context) {
	h, ok := a.host.(*windowHost)
	if !ok || a.root == "" {
		return
	}
	title := filepath.Base(a.root) // the project alone: the tab strip below names the file
	if title != h.tabs.title {
		platform.SetProjectTabTitle(h.win, title)
		h.tabs.title = title
	}
	tabs, active := platform.ProjectTabGroupInfo(h.win)
	count := len(tabs)
	if count != h.tabs.count {
		h.tabs.count = count
		h.RefreshMenu()
	}
	platform.HideSystemProjectTabs(h.win)
	if count < 2 {
		return
	}
	pal := theme.Of(c)
	bar := ui.Row(c.Key("project-tabs")).FillWidth().Height(editorTabBarHeight).Shrink(0).AlignItems(ui.Stretch).
		Background(pal.ProjectTabBar).BorderWidth(0, 0, 1, 0).BorderColor(pal.Hairline)
	bar.Children(func() {
		for i, info := range tabs {
			id := info.Handle
			label := info.Title
			tab := ui.ButtonBase(c.Key(id)).Grow(1).Basis(0).MinWidth(0).Clip().Padding(0, 22).Center().KeepFocus().Label(label).Tooltip(label)
			tint := pal.Muted
			if i == active {
				tab.Background(pal.Toolbar)
				tint = pal.Text
			} else if tab.Hovered() {
				tab.Background(pal.TabHover)
			}
			tab.Children(func() {
				ui.Text(c, label).TextColor(tint).FontSize(widget.FontSize(c, 12)).SingleLine().Ellipsis("…").MinWidth(0).Shrink(1)
				if tab.Hovered() {
					close := ui.ButtonBase(c).Absolute().Right(4).Top((editorTabBarHeight-16)/2).Size(16, 16).Center().KeepFocus().Label(locales.MsgClose() + label)
					close.Children(func() { glyph.Draw(c, glyph.CloseSmall, 16, pal.Muted) })
					close.OnClick(func() { h.win.Update(func() { platform.CloseProjectTab(id) }) })
				}
			})
			tab.OnClick(func() { h.win.Update(func() { platform.SelectProjectTab(h.win, id) }) })
			if _, _, ended := tab.DragEnded(); ended {
				x, y, over := bar.PointerPosition()
				width := bar.LayoutBounds().W
				if !over && (y < -4 || y > editorTabBarHeight+4 || x < 0 || x > width) {
					h.win.Update(func() { platform.DetachProjectTab(h.win, id) })
				} else if over && width > 0 {
					target := min(int(x/width*float32(count)), count-1)
					if target != i {
						targetID := tabs[target].Handle
						before := target < i
						h.win.Update(func() { platform.ReorderProjectTab(h.win, id, targetID, before) })
					}
				}
			}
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
