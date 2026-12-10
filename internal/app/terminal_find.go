// INPUT: 终端插件的搜索（Search / SearchNext / SearchPrevious / OnSearch）。
// OUTPUT: 终端的查找条（Cmd+F，非 macOS 为 Ctrl+F）：输入即高亮匹配、计数、上下切换、Esc 关闭。
// POS: 终端面板内的查找，对应 IntelliJ 终端的 Find。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// termFind is a terminal's find bar, as IntelliJ's terminal search: the
// text looked for, whether the bar shows and takes the keyboard next
// frame, and how the search goes.
type termFind struct {
	open, focus bool
	query       string
	status      terminal.SearchStatus
}

// termFindKey reports whether a key the terminal sees is Find: Cmd+F,
// Ctrl+F off macOS, as IntelliJ's terminal takes it.
func termFindKey(mods ui.Modifiers, key ui.Key) bool { return mods == ui.Cmd && key == ui.KeyF }

// openTermFind shows the find bar of p with the keyboard in it, searching
// again for what it looked for last.
func (a *App) openTermFind(p *termPane) {
	f := &p.find
	f.open, f.focus = true, true
	if f.query != "" && p.term != nil {
		p.term.Search(f.query)
	}
}

// closeTermFind hides the find bar of p, ends its search and gives the
// terminal the keyboard back.
func (a *App) closeTermFind(p *termPane) {
	p.find.open, p.find.status = false, terminal.SearchStatus{}
	if p.term != nil {
		p.term.EndSearch()
	}
	a.term.focus = p
}

// termFindBar is the find bar over the top right of p's terminal: the
// text, how many matches, Previous (older, up) and Next (newer, down)
// Occurrence, and Close. Enter goes up the output, Shift+Enter down;
// Escape closes it.
func (a *App) termFindBar(p *termPane) {
	f := &p.find
	a.when(func() bool { return f.open && p.term != nil }, func() { a.termFindBox(p) })
}

func (a *App) termFindBox(p *termPane) {
	f := &p.find
	pal := theme.Of()
	near, far := style.LightDark(theme.Shade(0.08), theme.Shade(0.30)), style.LightDark(theme.Shade(0.14), theme.Shade(0.40))
	ui.Row().Style(style.Position(style.Absolute), style.Top(6), style.Right(18), style.Height(32), style.Padding(0, 4, 0, 8), style.Gap(2), style.Align(style.Center), style.Radius(6), style.Background(pal.Popover), style.BorderWidth(1), style.BorderColor(pal.PopoverEdge), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: near}, style.BoxShadow{X: 0, Y: 6, Blur: 16, Spread: 0, Color: far})).
		Label(locales.Find()).Children(func() {
		glyph.Draw(glyph.Search, 14, pal.Muted)
		query := bind(a, &f.query, func() {
			p.term.Search(f.query)
			if f.query == "" {
				f.status = terminal.SearchStatus{}
			}
		})
		input := ui.TextInput(query)
		selectAll := func() { input.SetTextSelection(0, len([]rune(f.query))) }
		input.OnTextKey(func(k ui.TextKey) bool {
			switch {
			case k.Key == ui.KeyEnter && k.Mods == 0:
				p.term.SearchNext()
			case k.Key == ui.KeyEnter && k.Mods == ui.Shift:
				p.term.SearchPrevious()
			case k.Key == ui.KeyEscape && k.Mods == 0:
				a.do(func() { a.closeTermFind(p) })()
			case termFindKey(k.Mods, k.Key):
				selectAll()
			default:
				return false
			}
			return true
		})
		field := input.Label(locales.Find()).Style(style.Width(200), style.Height(26), style.Padding(0, 6), style.BorderWidth(0), style.Background(style.Transparent))
		ui.Watch(a.flag(func() bool { return f.focus }), func(focus, _ bool) {
			if focus {
				f.focus = false
				field.Focus()
				selectAll()
			}
		})
		ui.Show(a.flag(func() bool { return f.query != "" }), func() {
			none := a.flag(func() bool { return f.status.Total == 0 && !f.status.Searching })
			ui.Text(a.text(func() string {
				if f.status.Total == 0 && !f.status.Searching {
					return locales.MsgNoMatches()
				}
				return fmt.Sprintf("%d/%d", f.status.Selected, f.status.Total)
			})).Style(style.FontSize(widget.FontSize(12)), style.TextColor(pal.Muted), style.When(none, style.TextColor(pal.Err)), style.SingleLine(true), style.Padding(0, 6), style.NoShrink(true))
		})
		none := a.flag(func() bool { return f.status.Total == 0 })
		prev, next := locales.TerminalFindPrevious(), locales.TerminalFindNext()
		widget.GlyphButton(glyph.ChangeUp, prev, prev+" (Enter)", false, none).OnClick(a.do(p.term.SearchNext))
		widget.GlyphButton(glyph.ChangeDown, next, next+" (Shift+Enter)", false, none).OnClick(a.do(p.term.SearchPrevious))
		closeLabel := locales.TerminalFindClose()
		widget.GlyphButton(glyph.CloseSmall, closeLabel, closeLabel+" (Esc)", false, false).OnClick(a.do(func() { a.closeTermFind(p) }))
	})
}
