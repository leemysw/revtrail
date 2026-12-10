// INPUT: config 最近项目与 glyph.AppIcon。
// OUTPUT: 欢迎窗口：介绍、操作（含 Clone Repository）与最近项目列表。
// POS: 未打开文件夹时的窗口。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"os"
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

// The welcome window, after Xcode's: the app's icon, name and actions on
// the left, the folders opened lately on the right.

var (
	appIcon = glyph.AppIcon
)

// welcomeWindow fills the welcome window (welcomeWindowSize), its title
// bar hidden behind the left side, as Xcode's.
func (a *App) welcomeWindow() {
	ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Height(s.Fill)).DragWindow().Children(func() {
		a.welcomeIntro()
		a.welcomeRecent()
	})
	ui.Show(a.flag(func() bool { return a.git.clone != nil }), a.cloneModal)
}

// The welcome window's size, which does not change, as Xcode's.
const welcomeWidth, welcomeHeight = 740, 440

// welcomeIntro is the left side: the icon, the name, the version and what
// to do.
func (a *App) welcomeIntro() {
	ui.Column().Style(s.Grow(1), s.Shrink(1), s.Height(s.Fill), s.Background(theme.Of().WelcomeLeft), s.Padding(16, 28, 18, 28)).Children(func() {
		ui.Box().Style(s.Height(26)) // under the window's buttons
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Image(appIcon).Style(s.Width(96), s.Height(96))
			ui.Text("Revtrail").Style(s.FontSize(widget.FontSize(28)), s.FontWeight(s.Bold), s.TextColor(theme.Of().Text), s.TextAlign(s.Center))
			if a.version != "" {
				ui.Text(locales.MsgVersion()+a.version).Style(s.FontSize(widget.FontSize(13)), s.TextColor(theme.Of().Muted))
			}
			ui.Box().Style(s.Height(12))
			ui.Column().Style(s.Gap(2), s.Width(300)).Children(func() {
				a.welcomeAction(glyph.WelcomeOpen, "Open Folder…", "Read the source of a folder", widget.ShortcutLabel("O"), a.openFolderDialog)
				a.welcomeAction(glyph.WelcomeOpen, "Open File…", "Read a single file", "", a.openFileDialog)
				a.welcomeAction(glyph.Git, locales.WelcomeClone(), locales.WelcomeCloneDetail(), "", a.openClone)
				on(a, a.lastFolder, func(last string) {
					if last != "" {
						a.welcomeAction(glyph.WelcomeReopen, "Reopen "+filepath.Base(last), tildePath(last), "", func() { a.openRecent(last) })
					}
				})
			})
			ui.Show(a.flag(func() bool { return a.welcomeNote != "" }), func() {
				ui.Text(a.text(func() string { return a.welcomeNote })).Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Err), s.MaxWidth(380), s.TextAlign(s.Center), s.Padding(8, 0, 0, 0))
			})
		})
		showWelcome := bindFunc(a, func() bool { return !a.cfg.ReopenLast }, func(v bool) {
			a.cfg.ReopenLast = !v
			a.saveConfig()
		})
		ui.Checkbox(showWelcome, "Show this window when Revtrail launches").Style(s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted))
	})
}

// lastFolder is the folder opened last, unless it is the one open now.
func (a *App) lastFolder() string {
	if len(a.cfg.Recent) == 0 || a.cfg.Recent[0] == a.root {
		return ""
	}
	return a.cfg.Recent[0]
}

func (a *App) welcomeAction(icon *ui.SVG, title, detail, shortcut string, fn func()) {
	row := ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(10), s.Align(s.Center), s.Radius(8), s.Cursor(s.CursorPointer), s.Hover(s.Background(theme.Of().WelcomeHover))).Label(title)
	if shortcut != "" {
		row.Tooltip(shortcut)
	}
	row.OnClick(a.do(fn)).Children(func() {
		ui.Box().Style(s.Width(30), s.Height(30), s.NoShrink(true), s.Radius(7), s.Background(theme.Of().WelcomeTile), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			glyph.Draw(icon, 16, theme.Of().Text)
		})
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(widget.FontSize(13)), s.FontWeight(s.Bold), s.TextColor(theme.Of().Text), s.SingleLine(true))
			ui.Text(detail).Style(s.FontSize(widget.FontSize(11)), s.TextColor(theme.Of().Muted), s.SingleLine(true))
		})
	})
}

// welcomeRecent is the right side: the folders opened lately, newest
// first.
func (a *App) welcomeRecent() {
	ui.Column().Style(s.Width(280), s.NoShrink(true), s.Height(s.Fill), s.Background(theme.Of().WelcomeRight), s.BorderColor(theme.Of().Separator), s.Padding(10, 8), s.BorderWidth(0, 0, 0, 1)).Children(func() {
		recent := ui.NewMemoFunc(func() []string { a.track(); return slices.Clone(a.cfg.Recent) }, slices.Equal)
		a.when(func() bool { return len(recent.Get()) == 0 }, func() {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Text(locales.MsgNoRecentFolders()).Style(s.FontSize(widget.FontSize(13)), s.TextColor(theme.Of().Dim))
			})
		}, func() {
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.For(recent.Get, func(p string) string { return p }, a.recentRow)
				})
			})
		})
	})
}

func (a *App) recentRow(p string) {
	current := a.flag(func() bool { return p == a.root })
	row := ui.Row().Style(s.Width(s.Fill), s.Padding(7, 10), s.Gap(10), s.Align(s.Center), s.Radius(7), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(theme.Of().WelcomeHover)), s.When(current, s.Background(s.Palette.Selection))).Label(p).TooltipTruncated()
	row.OnClick(a.do(func() { a.openRecent(p) }))
	row.ContextMenu(func(m *ui.Menu) {
		m.Item("Open").OnClick(a.do(func() {
			a.openRecent(p)
		}))
		m.Separator()
		m.Item("Remove from Recents").OnClick(a.do(func() {
			a.cfg.RemoveRecent(p)
			a.saveConfig()
		}))
		m.Item("Clear Recents").OnClick(a.do(func() {
			a.cfg.ClearRecent()
		}))
	})
	row.Children(func() {
		glyph.Draw(glyph.WelcomeFolder, 22, theme.Of().Folder)
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.Gap(1)).Children(func() {
			ui.Text(filepath.Base(p)).Style(s.FontSize(widget.FontSize(13)), s.FontWeight(s.Bold), s.TextColor(theme.Of().Text), s.SingleLine(true))
			ui.Text(tildePath(filepath.Dir(p))).Style(s.FontSize(widget.FontSize(11)), s.TextColor(theme.Of().Muted), s.SingleLine(true))
		})
	})
}

// openRecent opens a recent folder, or goes back to it when it is open.
func (a *App) openRecent(p string) {
	if p == a.root {
		a.showWelcome = false
		return
	}
	a.openProject(p)
}

// tildePath shows a path in the home directory with ~.
func tildePath(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" || !workspace.Within(home, p) {
		return p
	}
	if p == home {
		return "~"
	}
	return "~" + string(filepath.Separator) + strings.TrimPrefix(p, home+string(filepath.Separator))
}
