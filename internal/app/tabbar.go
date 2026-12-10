// INPUT: 编辑器组的标签与文档状态。
// OUTPUT: 标签栏：标签样式、中键关闭、固定图标与右侧操作（Markdown 三种布局与 ⋮ 菜单）。
// POS: 标签栏绘制。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

const editorTabBarHeight = 32

// editorTabStyle draws a tab as GoLand's: the selected one underlined,
// blue in the focused group and gray in the others.
func editorTabStyle(active, focused bool) s.Attr {
	pal := theme.Of()
	if active {
		underline := pal.TabIndicatorInactive
		if focused {
			underline = pal.TabIndicator
		}
		return s.Of(s.Background(pal.Editor), s.BorderWidth(0, 0, 2, 0), s.BorderColor(underline))
	}
	return s.Hover(s.Background(pal.TabHover))
}

// shownTab is what a tab shows: the tab bar is made again when one of
// them changes.
type shownTab struct {
	key, path, name, label, tip    string
	page, modified, gone, untitled bool
	loading, pinned, preview       bool
	status                         byte
}

func (a *App) shownTabs(g *group) []shownTab {
	var tabs []shownTab
	for _, p := range g.order {
		path := p
		d := a.docs[path]
		diff := g.diffs[p]
		if diff != nil {
			path = filepath.Join(diff.root, diff.name)
			d = &doc{name: filepath.Base(diff.name)}
		}
		if d == nil {
			continue
		}
		t := shownTab{key: p, path: path, name: d.name, label: d.name, tip: workspace.RelPath(a.root, path), untitled: d.untitled,
			modified: d.buf != nil && d.buf.Modified(), gone: d.gone, loading: d.loading, pinned: g.pinned[p], preview: g.preview == p}
		if d.untitled {
			t.tip = d.name
		}
		if diff != nil {
			t.page = diff.page()
			if !t.page {
				t.label += " (" + diff.label() + ")"
				t.tip += " (" + diff.label() + ")"
			}
		}
		if diff == nil && !d.untitled {
			_, t.status = a.treeGitStatus(path)
		}
		tabs = append(tabs, t)
	}
	return tabs
}

// tabBarKey is all the tab bar shows of g.
func (a *App) tabBarKey(g *group) string {
	return fmt.Sprint(g.active, g == a.focus, a.cfg.GitStatus, a.shownTabs(g))
}

func (a *App) tabBar(g *group) {
	on(a, func() string { return a.tabBarKey(g) }, func(string) { a.tabStrip(g) })
}

func (a *App) tabStrip(g *group) {
	pal := theme.Of()
	tabs := a.shownTabs(g)
	// Names shown by more than one tab get their folder too.
	count := map[string]int{}
	for _, t := range tabs {
		count[t.name]++
	}
	compact := len(g.order) == 1
	focused := g == a.focus
	sel := ui.NewSignal(slices.IndexFunc(tabs, func(t shownTab) bool { return t.key == g.active }))
	ui.Watch(sel.Get, func(i, _ int) {
		if i >= 0 && i < len(tabs) && tabs[i].key != g.active {
			defer a.touch()
			a.userActivateIn(g, tabs[i].key)
		}
	})
	list := ui.TabsBase(sel)
	if compact {
		list.List.Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Overflow(s.Clip))
	}
	list.List.Style(s.Background(pal.Editor), s.Height(editorTabBarHeight-1), s.Align(s.Stretch)).Label(locales.MsgOpenFiles())
	list.List.OnDrop(func(v *tabDrag, _ ui.Point) {
		defer a.touch()
		a.dropTab(v, g, sideNone, len(g.order))
	})
	list.List.Children(func() {
		for i, t := range tabs {
			p := t.key
			active := p == g.active
			dropping := ui.NewSignal(false)
			hovered := ui.NewSignal(false)
			tab := list.Tab().Style(s.MaxWidth(240), s.Padding(0, 8), s.Gap(6), s.Overflow(s.Clip), s.Align(s.Center), s.Justify(s.Start), editorTabStyle(active, focused), s.When(dropping.Get, s.Background(pal.DropZone)))
			if compact {
				tab.Style(s.MinWidth(0), s.Shrink(1))
			}
			if active && !compact {
				tab.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
			tab.OnPointer(func(ev ui.PointerEvent) {
				switch {
				case ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && g.preview == p:
					defer a.touch()
					g.preview = ""
				case ev.Kind == ui.PointerRelease && ev.Button == 2:
					defer a.touch()
					a.closeTab(g, p) // a middle click closes a tab, as IntelliJ's
				}
			})
			tab.OnHover(hovered.Set)
			tab.ContextMenu(func(m *ui.Menu) { defer a.touch(); a.tabContextMenu(m, g, i, p) })
			tab.Drag(&tabDrag{from: g, path: p})
			tab.OnDragOver(func(v *tabDrag, over bool) { dropping.Set(over && v.path != p) })
			tab.OnDrop(func(v *tabDrag, _ ui.Point) {
				defer a.touch()
				a.dropTab(v, g, sideNone, i)
			})
			tab.Tooltip(t.tip)
			tab.Children(func() {
				if t.page {
					glyph.Draw(glyph.Git, 13, pal.Muted)
				} else {
					glyph.File(t.name, 13)
				}
				if t.modified {
					ui.Text("●").Style(s.FontSize(10), s.TextColor(s.Palette.Accent))
				}
				name := ui.Text(t.name).Style(s.FontSize(widget.FontSize(12)), s.SingleLine(true), s.Shrink(1), s.Italic(t.preview))
				switch {
				case t.gone:
					name.Style(s.Strikethrough(true), s.TextColor(pal.Muted))
				case t.status == 'I':
					name.Style(s.TextColor(pal.Dim))
				case a.cfg.GitStatus && t.status != 0:
					name.Style(s.TextColor(pal.GitFileColor(t.status)))
				case !active:
					name.Style(s.TextColor(pal.Muted))
				}
				if count[t.name] > 1 {
					ui.Text(filepath.Base(filepath.Dir(t.path))).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Dim), s.SingleLine(true), s.Shrink(2))
				}
				if t.loading {
					ui.Spinner().Style(s.FontSize(10))
				}
				if t.pinned {
					pin := ui.ButtonBase().Label(locales.TabUnpin()).Style(s.Width(16), s.Height(16), s.NoShrink(true), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(pal.Pill))).KeepFocus()
					pin.Children(func() { glyph.Draw(glyph.Pin, 16, pal.Muted) })
					pin.OnClick(a.do(func() { a.togglePin(g, p) }))
					return
				}
				ui.Show(func() bool { return active || hovered.Get() }, func() {
					cl := ui.ButtonBase().Label(locales.MsgClose()+t.label).Style(s.Width(16), s.Height(16), s.NoShrink(true), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.Hover(s.Background(pal.Pill))).KeepFocus()
					cl.Children(func() { glyph.Draw(glyph.CloseSmall, 16, pal.Muted) })
					cl.OnClick(a.do(func() { a.closeTab(g, p) }))
				}, func() {
					ui.Box().Style(s.Width(16), s.Height(16), s.NoShrink(true))
				})
			})
		}
	})
}

// tabActions are the actions right of g's tabs: a diff's, or a file's.
// They are made again when what they show changes.
func (a *App) tabActions(g *group) {
	width := g.focusHandle.Size()
	on(a, func() string {
		p := g.active
		if v := g.diffs[p]; isDiffTab(p) {
			return fmt.Sprint("diff", v != nil && v.state != nil && len(v.state.Hunks()) > 0, a.cfg.DiffUnified)
		}
		w := width.Get().Width
		return fmt.Sprint("file", p, w <= 0 || w >= 300, g.hexPreview[p], g.markdownModes[p], a.canViewBytes(p))
	}, func(key string) {
		if strings.HasPrefix(key, "diff") {
			a.diffActions(g)
			return
		}
		w := ui.Untrack(width.Get).Width
		a.fileActions(g, w <= 0 || w >= 300)
	})
}

func (a *App) diffActions(g *group) {
	v := g.diffs[g.active]
	if v == nil || v.state == nil {
		return
	}
	none := len(v.state.Hunks()) == 0
	widget.GlyphButton(glyph.ChangeUp, "Previous Change", "Previous Change", false, none).OnClick(a.do(func() {
		a.focus = g
		a.goToChange(-1)
	}))
	widget.GlyphButton(glyph.ChangeDown, "Next Change", "Next Change", false, none).OnClick(a.do(func() {
		a.focus = g
		a.goToChange(1)
	}))
	icon, tip := glyph.DiffInline, "Show Changes Inline"
	if a.cfg.DiffUnified {
		icon, tip = glyph.DiffSplit, "Show Changes Side by Side"
	}
	widget.GlyphButton(icon, tip, tip, false, false).OnClick(a.do(func() {
		a.focus = g
		a.toggleDiffLayout()
	}))
}

// fileActions are a file's: the layouts of a Markdown or SVG editor,
// in the ⋮ menu too when the group is narrow (wide false), then the ⋮
// menu, as IntelliJ's.
func (a *App) fileActions(g *group, wide bool) {
	p := g.active
	pal := theme.Of()
	relatedMenu := func(menu *ui.Menu) {
		menu.Item("Callers").OnClick(a.do(func() {
			a.focus = g
			a.findUsages(true, false)
		}))
		menu.Item("References").OnClick(a.do(func() {
			a.focus = g
			a.findUsages(false, false)
		}))
	}
	modes := []struct {
		mode  markdownMode
		icon  *ui.SVG
		label string
	}{
		{markdownSource, glyph.Lines, locales.PreviewEditorOnly()},
		{markdownSideBySide, glyph.EditorPreview, locales.PreviewEditorAndPreview()},
		{markdownRendered, glyph.PreviewOnly, locales.PreviewOnly()},
	}
	hexLabel := "Show File Bytes"
	if g.hexPreview[p] {
		hexLabel = "Show File"
	}
	toggleHex := func() {
		if g.hexPreview == nil {
			g.hexPreview = map[string]bool{}
		}
		g.hexPreview[p] = !g.hexPreview[p]
	}
	if hasPreview(p) && wide {
		for _, option := range modes {
			widget.IconButton(option.icon, option.label, option.label, !g.hexPreview[p] && g.markdownModes[p] == option.mode).OnClick(a.do(func() {
				a.setMarkdownMode(g, option.mode)
			}))
		}
		ui.Box().Style(s.Width(1), s.Height(16), s.Margin(0, 4), s.NoShrink(true), s.Background(pal.Separator))
	}
	label := locales.EditorActions()
	more := ui.ButtonBase().Label(label).Tooltip(label).Style(s.Width(28), s.Height(28), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.Hover(s.Background(pal.Pill)), s.Pressed(s.Background(pal.Pill))).KeepFocus()
	more.Children(func() { glyph.Draw(glyph.MoreVertical, 16, pal.Muted) })
	more.Menu(func(menu *ui.Menu) {
		if hasPreview(p) && !wide {
			for _, opt := range modes {
				menu.Item(opt.label).Checked(!g.hexPreview[p] && g.markdownModes[p] == opt.mode).OnClick(a.do(func() {
					a.setMarkdownMode(g, opt.mode)
				}))
			}
			menu.Separator()
		}
		if a.canViewBytes(p) {
			menu.Item(hexLabel).Checked(g.hexPreview[p]).OnClick(a.do(func() {
				toggleHex()
			}))
		}
		menu.Submenu(locales.MsgRelatedItems(), relatedMenu)
	})
}
