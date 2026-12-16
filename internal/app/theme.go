// INPUT: theme 包调色板与主题预设、窗口外观与字体设置。
// OUTPUT: (*App).colors、appearance、setTheme、chooseAppearance、chooseColorTheme、applyColorTheme、colorThemeKey：外观与配色主题切换及界面 / 编辑器主题。
// POS: App 的外观状态；帧内取色用 theme.Of()。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/theme"
)

// colors returns the palette of the appearance the app last drew in, for
// what is not drawn in a frame of its own.
func (a *App) colors() *theme.Palette {
	if a.theme != nil && !a.theme.Dark {
		return &theme.Light
	}
	return &theme.Dark
}

// colorThemeKey returns the normalized ID of the configured color theme preset.
func (a *App) colorThemeKey() string {
	return theme.PresetID(a.cfg.ColorTheme)
}

// appearanceKey is what the app's themes are made of.
type appearanceKey struct {
	prefs      ui.Preferences
	colorTheme string
	size       float32
	family     string
}

// appearance has the window follow the system's appearance, light or dark
// (unless the user chose one), its accent, contrast and text size, the chosen
// color theme preset, and the fonts of the settings: the app's themes follow,
// and the editors' with them.
func (a *App) appearance() {
	c := ui.Current()
	ui.Watch(func() appearanceKey {
		a.track()
		k := appearanceKey{
			prefs:      c.Preferences(),
			colorTheme: a.colorThemeKey(),
		}
		if a.cfg.CustomUIFont {
			k.size, k.family = float32(a.cfg.InterfaceFontSize()), a.cfg.UIFontFamily
		}
		return k
	}, func(k, _ appearanceKey) {
		theme.SetPreset(k.colorTheme)
		mk := func(base *ui.Theme) (*ui.Theme, *editor.Theme) {
			t, ed := theme.New(base.WithPreferences(k.prefs), k.prefs.TextScale)
			if k.size > 0 {
				t.FontSize = k.size
			}
			if k.family != "" {
				t.Font = k.family
			}
			return t, ed
		}
		light, edLight := mk(ui.LightTheme())
		dark, edDark := mk(ui.DarkTheme())
		a.edThemes = [2]*editor.Theme{edLight, edDark}
		c.SetThemes(light, dark)
		a.setTheme(ui.Untrack(c.Theme))
	})
	ui.Watch(c.Theme, func(t, _ *ui.Theme) { a.setTheme(t) })
}

// editorTheme is the editor theme of the window's appearance, followed
// by what calls it.
func (a *App) editorTheme() *editor.Theme {
	a.track()
	return a.edTheme
}

// setTheme takes the window's theme t: the editors take the editor theme
// of its appearance.
func (a *App) setTheme(t *ui.Theme) {
	a.theme = t
	ed := a.edThemes[0]
	if t.Dark {
		ed = a.edThemes[1]
	}
	if ed == nil || ed == a.edTheme {
		return
	}
	a.edTheme = ed
	for _, g := range a.groups() {
		for _, v := range g.diffs {
			for _, d := range v.diffStates() {
				d.Theme = a.edTheme
				d.Refresh()
			}
		}
	}
	if a.git.peek != nil {
		a.git.peek.diff.Theme = a.edTheme
		a.git.peek.diff.Refresh()
		if a.git.peek.original != nil {
			a.git.peek.original.Theme = a.peekTheme()
			a.git.peek.original.Refresh()
		}
	}
	for _, g := range a.groups() {
		for _, st := range g.eds {
			st.Theme = a.edTheme
			st.Refresh()
		}
	}
	// The previews: Find in Files', and the Find tool window's.
	for _, st := range []*editor.State{a.find.preview.ed, a.choicesPreview()} {
		if st != nil {
			st.Theme = a.edTheme
			st.Refresh()
		}
	}
	a.touch()
}

// choicesPreview is the code preview of the Find tool window, if any.
func (a *App) choicesPreview() *editor.State {
	if a.usages == nil {
		return nil
	}
	return a.usages.previewEditor
}

// chooseAppearance forces light or dark, or "" follows the system, and
// remembers it.
func (a *App) chooseAppearance(s string) {
	a.cfg.Appearance = s
	a.saveConfig()
	a.host.SetAppearance(s)
	a.host.RefreshMenu() // its radio items show the choice
}

// chooseColorTheme switches the active color theme preset, persists it, and
// refreshes all editors, terminals, and open windows.
func (a *App) chooseColorTheme(id string) {
	id = theme.SetPreset(id)
	a.cfg.ColorTheme = id
	a.saveConfig()
	a.applyColorTheme()
	if a.onThemeChange != nil {
		a.onThemeChange()
	}
}

// applyColorTheme refreshes this window's running terminals and triggers a
// redraw so all theme.Of() styles and editors pick up the active preset.
func (a *App) applyColorTheme() {
	a.refreshTerminalThemes()
	a.touch()
}
