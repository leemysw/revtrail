// INPUT: 提交选项（amend、签名等）与 workspace 路径。
// OUTPUT: Commit 工具窗口的标题行（Commit / Stash 标签、⋮、隐藏）、提交工具栏（刷新、回滚、显示差异、储藏、视图选项、定位、展开 / 折叠）与选项弹出按钮。
// POS: Commit 工具窗口顶部操作条。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"path/filepath"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

// commitHeading is the Commit tool window's header, as IntelliJ's: its
// Commit and Stash tabs, then its ⋮ menu and Hide.
func (a *App) commitHeading() {
	pal := theme.Of()
	ui.Row().Style(s.Width(s.Fill), s.Height(editorTabBarHeight), s.Padding(0, 8, 0, sidebarInset), s.Gap(2), s.Align(s.Center)).Children(func() {
		for _, tab := range []struct {
			label string
			stash bool
		}{{locales.MsgCommit(), false}, {locales.GitStashAction(), true}} {
			on := a.flag(func() bool { return a.git.stashTab == tab.stash })
			b := ui.ButtonBase().Label(tab.label).Style(s.Height(24), s.Padding(0, 6), s.Radius(4), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true), s.When(func() bool { return !on() }, s.Hover(s.Background(pal.Pill)))).KeepFocus()
			b.Children(func() {
				ui.Text(tab.label).Style(s.FontSize(widget.FontSize(13)), s.TextColor(func() s.Color {
					if on() {
						return pal.Text
					}
					return pal.Muted
				}), s.SingleLine(true))
			})
			b.OnClick(a.do(func() {
				a.git.stashTab = tab.stash
			}))
		}
		ui.Box().Style(s.Grow(1))
		ui.Row().Style(s.Gap(toolWindowActionGap), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			toolWindowAction(glyph.MoreVertical, locales.ToolOptions(), locales.ToolOptions(), 0, false).Menu(func(m *ui.Menu) {
				if !a.git.stashTab {
					a.commitViewOptions(m)
					return
				}
				m.Item(locales.GitClearAll()).Disabled(a.git.busy || len(a.git.stash.entries) == 0).OnClick(a.do(func() {
					a.clearStashes(len(a.git.stash.entries))
				}))
			})
			a.hideToolWindowAction()
		})
	})
}

func (a *App) commitToolbar() {
	ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill), s.Height(editorTabBarHeight), s.BorderColor(theme.Of().Hairline), s.Padding(0, sidebarInset), s.Gap(toolWindowActionGap), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		a.live(a.commitActions)
	})
}

// commitActions are the Commit toolbar's buttons, for the selection.
func (a *App) commitActions() {
	toolWindowAction(glyph.Refresh, "Refresh", locales.CommitRefresh(), 0, a.git.busy).OnClick(a.do(func() {
		a.git.scanned = time.Time{}
		a.refreshGit()
	}))
	selected := a.git.selectedFiles()
	var selectedFile string
	if len(a.git.selected) == 1 {
		for key := range a.git.selected {
			row := a.git.rows.byKey[key]
			if row.dir != "" {
				selectedFile = filepath.Join(row.root, filepath.FromSlash(row.dir))
			} else if !row.group && len(row.files) == 1 {
				selectedFile = filepath.Join(row.root, filepath.FromSlash(row.files[0].Path))
			}
		}
	}
	toolWindowAction(glyph.GitDiscard, locales.DiscardChanges(), locales.DiscardChanges(), 0, a.git.busy || len(selected) == 0).OnClick(a.do(func() {
		a.discardGitChanges(selected)
	}))
	toolWindowAction(glyph.ShowDiff, locales.CommitShowDiff(), locales.CommitShowDiff(), 0, len(selected) == 0).OnClick(a.do(func() {
		a.showGitDiff(selected[0], false)
	}))
	toolWindowAction(glyph.Stash, locales.GitStashChanges(), locales.GitStashChanges(), 0, a.git.busy || len(a.git.changes) == 0).OnClick(a.do(func() {
		a.promptStashChanges()
	}))
	opts := toolWindowAction(glyph.CommitView, locales.CommitViewOptions(), locales.CommitViewOptions(), 0, false)
	opts.Menu(a.commitViewOptions)
	ui.Box().Style(s.Width(1), s.Height(14), s.Background(theme.Of().Separator))
	toolWindowAction(glyph.LocateChange, locales.CommitRevealFile(), locales.CommitRevealFile(), 0, selectedFile == "" || !workspace.Within(a.root, selectedFile)).OnClick(a.do(func() {
		a.navigator = navFiles
		a.revealInTree(selectedFile)
	}))
	toolWindowAction(glyph.ExpandChanges, locales.CommitExpandAll(), locales.CommitExpandAll(), 0, len(a.git.changes) == 0).OnClick(a.do(func() {
		a.git.changeTreeExpansion = changesExpanded
		clear(a.git.foldedChanges)
	}))
	toolWindowAction(glyph.CollapseChanges, locales.CommitCollapseAll(), locales.CommitCollapseAll(), 0, len(a.git.changes) == 0).OnClick(a.do(func() {
		a.git.changeTreeExpansion = changesCollapsed
		clear(a.git.foldedChanges)
	}))
	if a.git.syncing != "" {
		ui.Box().Style(s.Grow(1))
		ui.Spinner().Style(s.FontSize(10)).Tooltip(a.git.syncing)
	}
}

// commitViewOptions are the change tree's view options, under the eye
// and the header's ⋮.
func (a *App) commitViewOptions(m *ui.Menu) {
	m.Item(locales.CommitGroupDirectory()).Checked(a.git.groupByDirectory).OnClick(a.do(func() {
		a.git.groupByDirectory = !a.git.groupByDirectory
		a.saveConfigSoon()
	}))
	m.Item(locales.CommitIgnored()).Checked(a.git.showIgnored).OnClick(a.do(func() {
		a.git.showIgnored = !a.git.showIgnored
		a.saveConfigSoon()
		a.refreshGit()
	}))
}

func (a *App) commitOptionsButton() {
	title := locales.CommitOptionsTitle()
	open := bind(a, &a.git.optionsOpen, nil)
	b := widget.GlyphButton(glyph.Gear, title, title, open.Get, a.flag(func() bool { return a.git.busy })).OnClick(func() { open.Set(!open.Peek()) })
	ui.PopoverBase(b, open, func(panel ui.Element) {
		pal := theme.Of()
		panel.Style(s.Width(280), s.Padding(14), s.Radius(8), s.Background(pal.Popover), s.BorderWidth(1), s.BorderColor(pal.PopoverEdge), s.Shadow(s.BoxShadow{X: 0, Y: 5, Blur: 18, Spread: 0, Color: theme.Shade(.24)}))
		ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
			ui.Text(title).Style(s.FontWeight(s.Bold))
			ui.Text(locales.CommitAuthor())
			ui.TextInput(bind(a, &a.git.commitAuthor, nil)).Placeholder("Name <email>").Style(s.Width(s.Fill)).Label(locales.CommitAuthor())
			ui.Checkbox(bind(a, &a.git.signOff, a.saveConfigSoon), locales.CommitSignOff())
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(pal.Separator))
			ui.Text(locales.CommitChecks()).Style(s.FontWeight(s.Bold))
			ui.Checkbox(bind(a, &a.git.checkWhitespace, a.saveConfigSoon), locales.CommitCheckWhitespace())
			ui.Checkbox(bind(a, &a.git.checkGoFormat, a.saveConfigSoon), locales.CommitCheckGoFormat())
		})
	})
}
