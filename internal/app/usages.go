// INPUT: 语言服务器找到的用法 / 定义 / 位置（defChoices）、光标位置与编辑器主题。
// OUTPUT: IntelliJ 的 Show Usages 弹窗（光标处的紧凑列表，点外面或 Esc 关闭）与底部 Find 工具窗口（按文件分组的结果树 + 代码预览）。
// POS: 多个跳转目标的两种展示：弹窗用来挑一个，Find 工具窗口用来逐个查看。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/glyph"
	"revtrail/internal/lsp"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

// symbolAt is the identifier around byte column col of line, as the
// usages' title names it.
func symbolAt(line string, col int) string {
	col = min(max(col, 0), len(line))
	word := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	start, end := col, col
	for start > 0 {
		r, n := utf8.DecodeLastRuneInString(line[:start])
		if !word(r) {
			break
		}
		start -= n
	}
	for end < len(line) {
		r, n := utf8.DecodeRuneInString(line[end:])
		if !word(r) {
			break
		}
		end += n
	}
	return line[start:end]
}

// usageSnippet is the code of t's line, its indentation dropped, cut
// around the symbol found: before it, it, and after it.
func usageSnippet(t target, enc string) (pre, hit, post string) {
	n := t.pos.Line - t.previewStart
	if n < 0 || n >= len(t.preview) {
		return t.name, "", ""
	}
	line := strings.TrimRight(t.preview[n], " \t\r")
	from := min(max(lsp.ColumnFromLSP(line, t.pos.Character, enc), 0), len(line))
	to := from
	if t.end.Line == t.pos.Line && t.end.Character > t.pos.Character {
		to = min(max(lsp.ColumnFromLSP(line, t.end.Character, enc), from), len(line))
	}
	cut := min(len(line)-len(strings.TrimLeft(line, " \t")), from)
	line, from, to = line[cut:], from-cut, to-cut
	return line[:from], line[from:to], line[to:]
}

// usageCode draws a snippet, its symbol bold on the match color.
func usageCode(pre, hit, post string, size float32) ui.Element {
	spans := []ui.Span{{Text: pre}}
	if hit != "" {
		spans = append(spans, ui.Span{Text: hit, Style: s.Of(s.FontWeight(s.Bold), s.Background(theme.Of().Match), s.Radius(2))})
	}
	spans = append(spans, ui.Span{Text: post})
	return ui.Spans(spans).Style(s.FontSize(widget.FontSize(size)), s.SingleLine(true), s.Overflow(s.ClipX))
}

// choicesCount is the popup's count, "5 references".
func choicesCount(ch *defChoices) string { return fmt.Sprintf("%d %s", len(ch.locs), ch.title) }

// usagesHeading is what the usages are of: "Run in internal/lsp/a.go".
func (a *App) usagesHeading(ch *defChoices) (name, where string) {
	if ch.symbol == "" {
		return ch.title, ""
	}
	return ch.symbol, locales.MsgIn() + filepath.ToSlash(workspace.RelPath(a.root, ch.from.Path))
}

// ----- Show Usages popup -----

const (
	usagesRowHeight = 24
	usagesMaxRows   = 14
)

// moveChoice moves the popup's selection by dir, around the ends.
func (ch *defChoices) moveChoice(dir int) {
	if n := len(ch.locs); n > 0 {
		ch.selected = ((ch.selected+dir)%n + n) % n
	}
}

// chooseUsage goes to the popup's location i.
func (a *App) chooseUsage(ch *defChoices, i int) {
	if a.choices == ch && i >= 0 && i < len(ch.locs) {
		a.jump(ch.g, ch.from, ch.locs[i], ch.enc)
	}
}

// usagesPopupView is IntelliJ's Show Usages: at the caret, as wide as its
// rows want, a row a location with its file, folder, line and code; a
// click outside it, or Escape, closes it.
func (a *App) usagesPopupView() {
	ch := a.choices
	c := ui.Current()
	pal := theme.Of()
	size := c.Size()
	dismiss := func() { a.choices = nil }

	// As wide as the widest row wants, within the window.
	place, code := 0, 0
	for _, t := range ch.locs {
		dir := filepath.ToSlash(workspace.RelPath(a.root, filepath.Dir(t.path)))
		place = max(place, len(filepath.Base(t.path))+len(dir)+len(fmt.Sprint(t.pos.Line+1))+4)
		code = max(code, len(t.name)+48)
	}
	// Its file's column: the icon, then name, folder and line with the
	// gaps between them.
	const charW = 7
	placeW := float32(min(place, 64))*charW + 14 + 3*6
	width := func() float32 {
		return min(max(placeW+float32(code)*charW+40, 440), 900, size.Get().Width-16)
	}
	rows := min(len(ch.locs), usagesMaxRows)
	height := float32(rows)*usagesRowHeight + 36 + 28 + 10
	x := func() float32 { return max(8, min(ch.anchor.X-24, size.Get().Width-width()-8)) }
	y := func() float32 {
		if y := ch.anchor.Y + 4; y+height <= size.Get().Height-8 {
			return y
		}
		return max(8, ch.anchor.Y-height-24)
	}
	window := ch.title == "references" || ch.title == "callers"
	ui.Overlay(func() {
		back := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).Modal()
		back.OverlayShortcut(0, ui.KeyEscape, a.do(dismiss))
		back.OverlayShortcut(0, ui.KeyEnter, a.do(func() { a.chooseUsage(ch, ch.selected) }))
		back.OverlayShortcut(0, ui.KeyUp, a.do(func() { ch.moveChoice(-1) }))
		back.OverlayShortcut(0, ui.KeyDown, a.do(func() { ch.moveChoice(1) }))
		if ch.title == locales.PlacesRecent() || ch.title == locales.PlacesChanged() {
			// Its key again shows the places edited only, as IntelliJ's.
			for _, cmd := range commands() {
				if cmd.name == "Recent Locations" && cmd.shortcutKey != 0 {
					back.OverlayShortcut(cmd.shortcutMods, cmd.shortcutKey, a.do(a.showRecentLocations))
				}
			}
		}
		back.Children(func() {
			ui.ButtonBase().Key("outside").Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).Label(locales.Close()).OnClick(a.do(dismiss))
			name, where := a.usagesHeading(ch)
			ui.Column().Style(s.Position(s.Absolute), s.Left(x), s.Top(y), s.Width(width), s.Radius(8), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(pal.PopoverEdge), s.Background(pal.Popover), s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: theme.Shade(.25)})).
				Role(ui.RoleMenu).Label(name + where).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Height(36), s.Padding(0, 6, 0, 12), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(name).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Shrink(1))
					ui.Text(where).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true), s.Shrink(2))
					ui.Box().Style(s.Grow(1))
					ui.Text(choicesCount(ch)).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true), s.NoShrink(true))
					if window {
						toolWindowAction(glyph.OpenInToolWindow, locales.UsagesOpenInFindWindow(), locales.UsagesOpenInFindWindow(), 0, false).OnClick(a.do(func() {
							a.choices = nil
							a.showUsagesWindow(&defChoices{g: ch.g, from: ch.from, enc: ch.enc, locs: ch.locs, title: ch.title, symbol: ch.symbol, buffers: ch.buffers, selected: ch.selected})
						}))
					}
				})
				ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(usagesMaxRows*usagesRowHeight), s.Padding(0, 4)).Label(locales.MsgNavigationResults()).Children(func() {
					ui.Column().Style(s.Width(s.Fill)).Children(func() {
						on(a, func() bool { return ch.buffers != nil }, func(bool) {
							for i, t := range ch.locs {
								a.usagesPopupRow(ch, i, t, placeW)
							}
						})
					})
				})
				ui.Text(a.text(func() string {
					if ch.selected < 0 || ch.selected >= len(ch.locs) {
						return ""
					}
					t := ch.locs[ch.selected]
					return fmt.Sprintf("%s:%d", filepath.ToSlash(workspace.RelPath(a.root, t.path)), t.pos.Line+1)
				})).Style(s.Width(s.Fill), s.Height(28), s.Padding(6, 12), s.Margin(4, 0, 0, 0), s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted), s.SingleLine(true), s.BorderColor(pal.Separator), s.BorderWidth(1, 0, 0, 0))
			})
		})
	})
}

// usagesPopupRow is a row of Show Usages: the file's icon, name, folder
// and line, then the line's code; a click goes to it.
func (a *App) usagesPopupRow(ch *defChoices, i int, t target, placeW float32) {
	pal := theme.Of()
	chosen := a.flag(func() bool { return ch.selected == i })
	dir := filepath.ToSlash(workspace.RelPath(a.root, filepath.Dir(t.path)))
	label := fmt.Sprintf("%s:%d", filepath.ToSlash(workspace.RelPath(a.root, t.path)), t.pos.Line+1)
	row := ui.ButtonBase().Key(i).Label(label).Style(s.Width(s.Fill), s.Height(usagesRowHeight), s.Padding(0, 8), s.Gap(10), s.Radius(4), s.Align(s.Center), s.Justify(s.Start),
		s.Hover(s.Background(pal.Pill)), s.When(chosen, s.Background(pal.ListSelection)))
	row.Children(func() {
		ui.Row().Style(s.Width(placeW), s.NoShrink(true), s.Gap(6), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
			glyph.File(filepath.Base(t.path), 14)
			ui.Text(filepath.Base(t.path)).Style(s.FontSize(widget.FontSize(12)), s.SingleLine(true), s.NoShrink(true))
			if dir != "." {
				ui.Text(dir).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true), s.Shrink(1), s.Ellipsis("…"))
			}
			ui.Text(fmt.Sprint(t.pos.Line+1)).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true), s.NoShrink(true))
		})
		pre, hit, post := usageSnippet(t, ch.enc)
		usageCode(pre, hit, post, 12).Style(s.Grow(1), s.Shrink(1))
	})
	row.OnClick(a.do(func() { a.chooseUsage(ch, i) }))
}

// ----- Find tool window -----

// showUsagesWindow shows ch in the Find tool window at the bottom, in
// the place of the Terminal or Git tool window there.
func (a *App) showUsagesWindow(ch *defChoices) {
	ch.window = true
	if ch.split <= 0 {
		ch.split = 50
	}
	a.usages = ch
	tp := &a.term
	if tp.open && !a.cfg.TerminalRight {
		tp.open, tp.focused, tp.focus = false, false, nil
		if tp.maximized == terminalWin {
			tp.maximized = noToolWin
		}
	}
	a.hideGitWindow()
	tp.usages = true
	if ch.buffers != nil {
		a.selectRelated(ch, ch.selected)
	}
}

func (a *App) hideUsagesWindow() { a.term.usages = false }

// closeUsages closes the Find tool window's tab, and with it the window.
func (a *App) closeUsages() {
	a.usages = nil
	a.term.usages = false
}

// usagesPanel is the Find tool window: its header, then the results'
// tree beside the code of the one selected.
func (a *App) usagesPanel() {
	pal := theme.Of()
	ui.Column().Key("find-window").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(pal.Sidebar)).Children(func() {
		ui.Row().Style(s.Height(editorTabBarHeight), s.Width(s.Fill), s.Gap(2), s.Padding(0, 6, 0, 10), s.Align(s.Center), s.Background(pal.TabBar), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(locales.UsagesFindWindow()).Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Margin(0, 6, 0, 0))
			on(a, func() *defChoices { return a.usages }, func(ch *defChoices) {
				if ch == nil {
					return
				}
				name := ch.symbol
				if name == "" {
					name = ch.title
				}
				tab := ui.Row().Style(s.Height(editorTabBarHeight), s.Padding(0, 4, 0, 8), s.Gap(4), s.Align(s.Center), s.NoShrink(true), s.Background(pal.Pill), s.BorderColor(s.Palette.Accent), s.BorderWidth(0, 0, 2, 0))
				tab.Children(func() {
					ui.Text(locales.UsagesTab(name)).Style(s.SingleLine(true))
					widget.GlyphButton(glyph.Close, locales.Close(), locales.Close(), false, false).OnClick(a.do(a.closeUsages))
				})
			})
			ui.Box().Style(s.Grow(1))
			toolWindowAction(glyph.Hide, locales.UsagesHide(), locales.UsagesHide(), 0, false).OnClick(a.do(a.hideUsagesWindow))
		})
		on(a, func() *defChoices { return a.usages }, func(ch *defChoices) {
			if ch == nil {
				return
			}
			if ch.collapsed == nil {
				ch.collapsed = map[string]bool{}
			}
			widget.SplitPanes(ui.SplitPercent, bind(a, &ch.split, nil), func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Label(locales.MsgNavigationResults()).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(4, 6)).Children(func() {
						on(a, func() string { return usagesShape(ch) }, func(string) { a.usagesTree(ch) })
					})
				})
			}, func() {
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(pal.Editor)).Children(func() {
					on(a, func() any {
						if ch.previewEditor != nil {
							return ch.previewEditor
						}
						return ch.buffers != nil
					}, func(any) {
						if ch.previewEditor == nil {
							message := locales.UsagesLoadingPreview()
							if ch.buffers != nil {
								message = locales.FindPreviewUnavailable()
							}
							ui.Text(message).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.Padding(12))
							return
						}
						editor.View(ch.previewEditor).Style(s.Grow(1), s.Width(s.Fill)).Label(locales.FindPreview())
					})
				})
			}).Style(s.Grow(1), s.Width(s.Fill))
		})
	})
}

// usagesShape is what the results' rows show, but for the selection: a
// click, which selects, leaves the rows be, for a second click to make it
// a double click.
func usagesShape(ch *defChoices) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%d %t", len(ch.locs), ch.buffers != nil)
	for _, t := range ch.locs {
		if ch.collapsed[t.path] {
			b.WriteString("\x00" + t.path)
		}
	}
	return b.String()
}

// usagesTree is the Find tool window's results, as IntelliJ's: what they
// are of and how many, then each file with its count and its lines,
// unless it is folded. A click previews a line, a double click opens it.
func (a *App) usagesTree(ch *defChoices) {
	pal := theme.Of()
	var paths []string
	lines := map[string][]int{}
	for i, t := range ch.locs {
		if _, ok := lines[t.path]; !ok {
			paths = append(paths, t.path)
		}
		lines[t.path] = append(lines[t.path], i)
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(24), s.Padding(0, 6), s.Gap(8), s.Align(s.Center)).Children(func() {
		name, where := a.usagesHeading(ch)
		ui.Text(name).Style(s.FontSize(widget.FontSize(12)), s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
		ui.Text(where).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true), s.Shrink(1))
		ui.Text(locales.UsagesResults(len(ch.locs))).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true), s.NoShrink(true))
	})
	for _, path := range paths {
		indices := lines[path]
		folded := ch.collapsed[path]
		file := ui.ButtonBase().Key(path).Style(s.Width(s.Fill), s.Height(24), s.Padding(0, 6, 0, 14), s.Gap(6), s.Radius(4), s.Align(s.Center), s.Justify(s.Start), s.Hover(s.Background(pal.Pill))).
			Label(locales.MsgToggle() + ch.title + locales.MsgIn() + workspace.RelPath(a.root, path)).Tooltip(path)
		file.Children(func() {
			ui.Box().Style(s.Width(12), s.Height(20), s.NoShrink(true), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if icon := glyph.Draw(glyph.Chevron, 9, pal.Muted); !folded {
					icon.Style(s.Rotate(90))
				}
			})
			glyph.File(filepath.Base(path), 14)
			ui.Text(filepath.Base(path)).Style(s.FontSize(widget.FontSize(12)), s.SingleLine(true), s.NoShrink(true))
			if dir := filepath.ToSlash(workspace.RelPath(a.root, filepath.Dir(path))); dir != "." {
				ui.Text(dir).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true), s.Shrink(1), s.Ellipsis("…"))
			}
			ui.Text(locales.UsagesResults(len(indices))).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted), s.SingleLine(true), s.NoShrink(true))
		})
		file.OnClick(a.do(func() { ch.collapsed[path] = !ch.collapsed[path] }))
		if folded {
			continue
		}
		for _, i := range indices {
			t := ch.locs[i]
			label := fmt.Sprintf("%s:%d", workspace.RelPath(a.root, t.path), t.pos.Line+1)
			row := ui.ButtonBase().Key(i).Style(s.Width(s.Fill), s.Height(22), s.Padding(0, 6, 0, 46), s.Gap(10), s.Radius(4), s.Align(s.Center), s.Justify(s.Start),
				s.Hover(s.Background(pal.Pill)), s.When(a.flag(func() bool { return ch.selected == i }), s.Background(pal.ListSelection))).
				Label(label).Tooltip(locales.MsgSelectToPreviewDoubleClickToOpen())
			row.Children(func() {
				ui.Text(fmt.Sprint(t.pos.Line+1)).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true), s.NoShrink(true), s.MinWidth(28))
				pre, hit, post := usageSnippet(t, ch.enc)
				usageCode(pre, hit, post, 12).Style(s.Grow(1), s.Shrink(1))
			})
			row.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && a.usages == ch {
					defer a.touch()
					a.openUsage(ch, t)
				}
			})
			row.OnClick(a.do(func() {
				if a.usages == ch {
					a.selectRelated(ch, i)
				}
			}))
		}
	}
}

// openUsage opens t from the Find tool window, in the group the usages
// were found from while it is there.
func (a *App) openUsage(ch *defChoices, t target) {
	g := ch.g
	if !slices.Contains(a.groups(), g) {
		g = a.focus
	}
	a.jump(g, ch.from, t, ch.enc)
	if st := a.activeEditor(); st != nil {
		a.focusEditor = st
	}
}

// usagesStripeButton is the Find tool window's button on the left stripe,
// there once it has results, as IntelliJ's.
func (a *App) usagesStripeButton() {
	on(a, func() bool { return a.usages != nil }, func(has bool) {
		if !has {
			return
		}
		stripeButton(glyph.FindWindow, locales.UsagesFindWindow(), locales.UsagesFindWindow(), a.flag(func() bool { return a.term.usages }), false).OnClick(a.do(func() {
			if a.term.usages {
				a.hideUsagesWindow()
			} else {
				a.showUsagesWindow(a.usages)
			}
		}))
	})
}
