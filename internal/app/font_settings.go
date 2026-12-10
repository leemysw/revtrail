// INPUT: 系统字体列表与 config 字体设置。
// OUTPUT: 字体选择弹窗与预览。
// POS: 设置 › 外观里的字体控件。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/locales"
)

func (a *App) fontPreview(terminal bool) {
	ui.Column().Style(style.Width(style.Fill), style.Padding(12, 14), style.Gap(2), style.Radius(10), style.Background(theme.Of().Card), style.BorderWidth(1), style.BorderColor(theme.Of().Separator)).Children(func() {
		a.live(func() {
			family, size := a.cfg.FontFamily, a.cfg.EditorFontSize()
			if terminal {
				family, size = a.terminalFont().Family, a.cfg.TerminalFontSize()
			}
			if family == "" {
				family = "monospace"
			}
			lines := []string{"func main() {", "    fmt.Println(\"Hello, world!\")", "}"}
			if terminal {
				lines = []string{"~/project $ go test ./...", "ok    example/project    0.24s"}
			}
			for i, line := range lines {
				t := ui.Text(line).Style(style.Font(family), style.FontSize(float32(size)), style.SingleLine(true))
				if i == 1 {
					t.Style(style.TextColor(theme.Of().Muted))
				}
			}
		})
	})
}

type fontTarget int

const (
	fontEditor fontTarget = iota
	fontTerminal
	fontInterface
)

func (a *App) fontChoice(target fontTarget) (family, fallback string) {
	switch target {
	case fontInterface:
		return a.cfg.UIFontFamily, locales.System()
	case fontTerminal:
		return a.cfg.TermFontFamily, locales.MsgAutomaticTerminalFont()
	default:
		return a.cfg.FontFamily, "System Monospace"
	}
}

func (a *App) fontPicker(target fontTarget) {
	st := &a.settings
	labeled(locales.MsgFontFamily(), "")
	ui.Text(a.text(func() string {
		if family, fallback := a.fontChoice(target); family != "" {
			return family
		} else {
			return fallback
		}
	})).Style(style.TextColor(theme.Of().Muted), style.SingleLine(true), style.Shrink(1))
	button := ui.Button(locales.MsgChoose()).Label(locales.MsgChooseFont())
	button.OnClick(a.do(func() {
		st.fontTarget = target
		st.fontFilter0 = 0
		if target == fontInterface {
			st.fontFilter0 = 1
		}
		a.host.OpenFontPopover(button.Bounds())
	}))
}

func (a *App) fontPopover() {
	c := ui.Current()
	a.appearance()
	st := &a.settings
	vibrant := c.Vibrancy()
	c.Root().Style(style.Dynamic(func() style.Attr {
		if vibrant.Get() {
			return style.Background(style.Transparent)
		}
		return style.Background(theme.Of().Popover)
	}))
	if st.fontFamilies == nil && !st.fontLoading {
		st.fontLoading = true
		go func() {
			families := ui.FontFamilies()
			a.post.Post(func() {
				a.settings.fontFamilies = families
				a.settings.fontLoading = false
			})
		}()
	}
	query := ui.NewSignal("")
	filter := ui.NewSignal(st.fontFilter0)
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(8), style.Gap(6)).Children(func() {
		ui.SearchField(query).Placeholder(locales.MsgSearchFonts2()).Label(locales.MsgSearchFonts()).Style(style.Width(style.Fill)).AutoFocus()
		ui.Segmented(filter, locales.MsgMonospaced(), locales.MsgAllFonts()).Label(locales.MsgFontFilter()).Style(style.Width(style.Fill))
		ui.ScrollView().Style(style.Width(style.Fill), style.Grow(1)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(1)).Children(func() {
				// The list follows the app's state, the query and the filter.
				ui.Dynamic(func() {
					a.track()
					if st.fontLoading {
						ui.Text(locales.MsgLoadingFonts()).Style(style.TextColor(theme.Of().Muted), style.Padding(8))
						return
					}
					family, fallback := a.fontChoice(st.fontTarget)
					q := strings.ToLower(strings.TrimSpace(query.Get()))
					mono := filter.Get() == 0
					count := 0
					if q == "" {
						a.fontOption("", fallback, family == "")
						count++
					}
					for _, f := range st.fontFamilies {
						if mono && !f.Monospaced || !strings.Contains(strings.ToLower(f.Name), q) {
							continue
						}
						a.fontOption(f.Name, f.Name, family == f.Name)
						count++
					}
					if count == 0 {
						ui.Text(locales.MsgNoFontsFound()).Style(style.TextColor(theme.Of().Muted), style.Padding(8))
					}
				})
			})
		})
	})
}

func (a *App) fontOption(family, label string, selected bool) {
	chosen := func() bool { return selected }
	row := ui.ButtonBase().Key("font:"+family).Label(label).Style(style.Width(style.Fill), style.Padding(7, 10), style.Radius(8))
	if selected {
		row.Style(style.Background(style.Palette.Accent))
	} else {
		row.Style(style.Hover(style.Background(theme.Of().Pill)))
	}
	row.Children(func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center)).Children(func() {
			ui.Text(label).Style(style.Grow(1), style.SingleLine(true), style.TextColor(rowText(chosen, theme.Of().Text)))
			if selected {
				glyph.Draw(glyph.Check, 12, theme.OnAccent)
			}
		})
	})
	row.OnClick(a.do(func() {
		switch a.settings.fontTarget {
		case fontInterface:
			a.cfg.UIFontFamily = family
			a.settingsChanged()
		case fontTerminal:
			a.cfg.TermFontFamily = family
			a.applyTerminalPrefs()
			a.settingsChanged()
		case fontEditor:
			a.cfg.FontFamily = family
			a.applyEditorPrefsAll()
			a.settingsChanged()
		}
		a.host.CloseFontPopover()
	}))
}
