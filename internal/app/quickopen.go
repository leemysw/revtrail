// INPUT: find.go 中的 quickOpen 状态。
// OUTPUT: Search Everywhere 弹窗：标签（All / Files / Symbols / Actions / Text）、输入框与结果行。
// POS: 搜索弹窗的界面层。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

func (a *App) searchPopup() {
	c := ui.Current()
	size := c.Size()
	w := func() float32 { return size.Get().Width }
	h := func() float32 { return size.Get().Height }
	on(a, func() bool { return a.find.open }, func(find bool) {
		open := bindFunc(a, func() bool { return true }, func(v bool) {
			if !v {
				a.find.open, a.quick.open = false, false
			}
		})
		ui.DialogBase(open, func(back, panel ui.Element) {
			for _, k := range []struct {
				mods ui.Modifiers
				key  ui.Key
				fn   func()
			}{
				{ui.Cmd | ui.Shift, ui.KeyF, a.openFindPopup},
				{ui.Cmd | ui.Shift, ui.KeyO, a.openQuickly},
				{ui.Cmd | ui.Shift, ui.KeyA, a.openPalette},
				{ui.Cmd | ui.Alt, ui.KeyO, func() { a.openQuickPanel("#") }},
			} {
				panel.OverlayShortcut(k.mods, k.key, a.do(k.fn))
			}
			if find {
				back.Style(style.Background(style.Transparent))
				panel.Style(style.Width(func() float32 { return min(660, w()-24) }), style.Height(func() float32 { return min(640, h()-40) }), style.Radius(8), style.Background(theme.Of().Popover),
					style.BorderWidth(1), style.BorderColor(theme.Of().PopoverEdge), style.Shadow(style.BoxShadow{Y: 5, Blur: 20, Color: theme.Shade(.3)}))
				a.workspaceSearch()
				return
			}
			back.Style(style.Background(theme.Shade(.16)))
			panel.Style(style.Width(func() float32 { return min(680, w()-32) }), style.Height(func() float32 { return min(450, h()-48) }), style.Radius(8), style.Padding(10), style.Background(theme.Of().Popover),
				style.BorderWidth(1), style.BorderColor(theme.Of().PopoverEdge), style.Shadow(style.BoxShadow{Y: 10, Blur: 28, Color: theme.Shade(.3)}))
			ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Gap(6)).Children(func() {
				ui.Row().Style(style.Align(style.Stretch), style.Width(style.Fill), style.Gap(4)).Children(func() {
					for _, tab := range searchTabs() {
						chosen := a.flag(func() bool { return a.currentSearchTab() == tab.id })
						b := ui.ButtonBase().Style(style.Padding(5, 10), style.Radius(4), style.When(chosen, style.Background(theme.Of().SelectedRow))).KeepFocus().Label(tab.label)
						b.Children(func() { ui.Text(tab.label).Style(style.FontSize(widget.FontSize(12))) })
						b.OnClick(a.do(func() {
							_, text := splitSearchMode(a.quick.query)
							a.chooseSearchTab(tab.id, text)
						}))
					}
				})
				a.quickOpenPanel()
			})
		})
	})
}

// splitSearchMode parts a query of Search Everywhere into the prefix
// telling its tab, if any, and the text.
func splitSearchMode(query string) (mode, text string) {
	if len(query) > 0 && strings.ContainsRune("#@>:", rune(query[0])) {
		return query[:1], query[1:]
	}
	return "", query
}

// currentSearchTab is the tab of Search Everywhere the query is in.
func (a *App) currentSearchTab() string {
	mode, _ := splitSearchMode(a.quick.query)
	switch {
	case mode == "" && a.quick.all:
		return "all"
	case mode == "@" || mode == ":":
		return "#"
	}
	return mode
}

type searchTab struct{ id, label string }

// searchTabs are Search Everywhere's tabs, in IntelliJ's order: All,
// Files, Symbols, Actions and Text. Each but All and Text is the prefix
// its query starts with.
func searchTabs() []searchTab {
	return []searchTab{{"all", locales.SearchAllTab()}, {"", locales.Files()}, {"#", locales.SearchSymbolsTab()}, {">", locales.SearchActionsTab()}, {"text", locales.SearchTextTab()}}
}

// chooseSearchTab shows tab id of Search Everywhere with text typed.
func (a *App) chooseSearchTab(id, text string) {
	switch id {
	case "text":
		a.find.opts.Query = text
		a.openFindPopup()
	case "all":
		a.openQuickPanel(text)
		a.quick.all = true
	default:
		a.openQuickPanel(id + text)
	}
}

// cycleSearchTab moves to the next or the previous tab, as Tab and
// Shift+Tab do in IntelliJ's Search Everywhere.
func (a *App) cycleSearchTab(step int) {
	_, text := splitSearchMode(a.quick.query)
	mode := a.currentSearchTab()
	tabs := searchTabs()
	i := slices.IndexFunc(tabs, func(t searchTab) bool { return t.id == mode })
	a.chooseSearchTab(tabs[(i+step+len(tabs))%len(tabs)].id, text)
}

// quickItem is a row of Open Quickly: its index and what it shows, as
// its key, which changes as the row shows otherwise.
type quickItem struct {
	i   int
	key string
}

// The states of Open Quickly under its field.
const (
	quickNoEditor = iota + 1
	quickLineHint
	quickNoFolder
	quickUntrusted
	quickSymbolHint
	quickSymbolsLoading
	quickSymbolsFailed
	quickListing
	quickListFailed
	quickNoMatches
	quickFiles
	quickCommands
	quickSymbols
)

// quickOpenPanel searches files, or commands when the query starts with >.
func (a *App) quickOpenPanel() {
	q := &a.quick
	ui.Row().Style(style.Padding(4, 8), style.Gap(8), style.Align(style.Center)).Children(func() {
		glyph.Draw(glyph.Search, 20, theme.Of().Muted)
		in := ui.TextInput(bind(a, &q.query, nil)).Placeholder(locales.Search())
		in.OnSubmit(a.do(func() { a.chooseQuick(q.sel) }))
		// The field has the keyboard: it takes the list's keys.
		in.OnTextKey(func(k ui.TextKey) bool {
			var fn func()
			switch {
			case k.Mods == 0 && k.Key == ui.KeyEscape:
				fn = func() { q.open = false }
			case k.Mods == 0 && k.Key == ui.KeyTab:
				fn = func() { a.cycleSearchTab(1) }
			case k.Mods == ui.Shift && k.Key == ui.KeyTab:
				fn = func() { a.cycleSearchTab(-1) }
			case k.Mods == 0 && (k.Key == ui.KeyDown || k.Key == ui.KeyUp):
				fn = func() {
					if k.Key == ui.KeyDown {
						q.sel = min(q.sel+1, len(q.results)-1)
					} else {
						q.sel = max(q.sel-1, 0)
					}
					if q.list != nil && q.sel >= 0 {
						q.list.ScrollTo(q.sel, style.Center)
					}
				}
			default:
				return false
			}
			a.do(fn)()
			return true
		})
		in.Label(locales.Search()).Style(style.FontSize(widget.FontSize(20)), style.Grow(1), style.Background(style.Transparent), style.BorderWidth(0)).AutoFocus()
	})
	hint := func(text string) {
		ui.Text(text).Style(style.TextColor(theme.Of().Muted), style.Padding(8))
	}
	busy := func(text string) {
		ui.Row().Style(style.Align(style.Stretch), style.Padding(8), style.Gap(8)).Children(func() {
			ui.Spinner()
			ui.Text(text).Style(style.TextColor(theme.Of().Muted))
		})
	}
	on(a, a.quickState, func(state int) {
		switch state {
		case quickNoEditor:
			hint(locales.Catalog.Format(i18n.Locale(), "fileSymbolsOpenText", nil))
		case quickLineHint:
			hint(locales.Catalog.Format(i18n.Locale(), "goToLineHint", nil))
		case quickNoFolder:
			hint(locales.MsgOpenAFolderToSearchFilesOrType())
		case quickUntrusted:
			ui.Button(locales.MsgTrustFolderToSearchSymbols()).OnClick(a.do(func() {
				query := q.query
				q.open = false
				a.trustAsk = true
				a.afterTrust = func() { a.openQuickPanel(query) }
			}))
		case quickSymbolHint:
			hint(locales.MsgTypeASymbolNameToSearchTheWorkspace())
		case quickSymbolsLoading:
			busy(locales.MsgSearchingSymbols())
		case quickSymbolsFailed:
			ui.Text(a.text(func() string {
				if q.symbolErr == nil {
					return ""
				}
				return q.symbolErr.Error()
			})).Style(style.TextColor(theme.Of().Err), style.Padding(8))
		case quickListing:
			busy(locales.MsgListingFiles())
		case quickListFailed:
			ui.Text(a.text(func() string {
				if q.err == nil {
					return ""
				}
				return q.err.Error()
			})).Style(style.TextColor(theme.Of().Err), style.Padding(8))
		case quickNoMatches:
			hint(locales.MsgNoMatches())
		default:
			ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(theme.Of().Separator))
			label := locales.Files()
			switch state {
			case quickCommands:
				label = "Commands"
			case quickSymbols:
				label = "Symbols"
			}
			items := ui.NewMemoFunc(func() []quickItem {
				a.track()
				out := make([]quickItem, len(q.results))
				for i := range q.results {
					out[i] = quickItem{i, a.quickKey(i)}
				}
				return out
			}, slices.Equal)
			q.list = ui.List(items.Get, func(it quickItem) string { return it.key }, func(it quickItem, _ ui.ListRow) { a.quickRow(it.i) }).
				Style(style.Grow(1), style.Width(style.Fill), style.MaxHeight(380)).Label(label)
			if state == quickSymbols {
				q.list.Style(style.Height(func() float32 { return float32(min(len(items.Get()), 10)) * 36 }))
			}
		}
	})
}

// quickState is what Open Quickly shows under its field.
func (a *App) quickState() int {
	q := &a.quick
	commandMode := strings.HasPrefix(q.query, ">")
	fileSymbolMode := strings.HasPrefix(q.query, "@")
	symbolMode := strings.HasPrefix(q.query, "#") || fileSymbolMode
	lineMode := strings.HasPrefix(q.query, ":")
	switch {
	case fileSymbolMode && a.activeEditor() == nil:
		return quickNoEditor
	case lineMode && len(q.results) == 0:
		return quickLineHint
	case !commandMode && !lineMode && !(fileSymbolMode && isMarkdown(q.filePath)) && a.root == "":
		return quickNoFolder
	case symbolMode && !(fileSymbolMode && isMarkdown(q.filePath)) && !a.cfg.IsTrusted(a.root):
		return quickUntrusted
	case symbolMode && !fileSymbolMode && strings.TrimSpace(q.query[1:]) == "":
		return quickSymbolHint
	case symbolMode && q.symbolLoading && len(q.results) == 0:
		return quickSymbolsLoading
	case symbolMode && q.symbolErr != nil:
		return quickSymbolsFailed
	case !commandMode && !symbolMode && !lineMode && q.listing:
		return quickListing
	case !commandMode && !symbolMode && !lineMode && q.err != nil:
		return quickListFailed
	case len(q.results) == 0:
		return quickNoMatches
	case commandMode:
		return quickCommands
	case symbolMode:
		return quickSymbols
	}
	return quickFiles
}

// quickKey is what row i of Open Quickly shows, chosen or not.
func (a *App) quickKey(i int) string {
	q := &a.quick
	chosen := i == q.sel
	if strings.HasPrefix(q.query, "#") || strings.HasPrefix(q.query, "@") {
		if i < len(q.symbols) {
			sym := q.symbols[i]
			return fmt.Sprintf("s%d:%v:%s:%s:%d", i, chosen, sym.name, sym.target.path, sym.target.pos.Line)
		}
		return fmt.Sprintf("s%d", i)
	}
	r := q.results[i]
	return fmt.Sprintf("%d:%v:%v:%s:%v", i, chosen, q.quickAction(i) && i == q.allFiles, r.Path, r.Hits)
}

func (a *App) quickRow(i int) {
	q := &a.quick
	r := q.results[i]
	if strings.HasPrefix(q.query, "#") || strings.HasPrefix(q.query, "@") {
		s := q.symbols[i]
		row := ui.Row().Style(style.Align(style.Stretch)).Key(i).Style(style.Width(style.Fill), style.Padding(8), style.Gap(8), style.Radius(8), style.Align(style.Center))
		if i == q.sel {
			row.Style(style.Background(style.Palette.Accent))
		}
		row.OnClick(a.do(func() { a.chooseQuick(i) }))
		row.Children(func() {
			ui.Text(s.name).Style(style.Grow(1), style.SingleLine(true))
			ui.Textf("%s:%d", workspace.RelPath(a.root, s.target.path), s.target.pos.Line+1).Style(style.TextColor(theme.Of().Muted), style.SingleLine(true))
		})
		return
	}
	if strings.HasPrefix(q.query, ">") || strings.HasPrefix(q.query, ":") || q.quickAction(i) {
		if q.quickAction(i) && i == q.allFiles {
			ui.Text(locales.SearchActionsTab()).Key("actions").Style(style.FontSize(widget.FontSize(11)), style.TextColor(theme.Of().Muted), style.Padding(6, 8, 2, 8))
		}
		row := ui.Row().Style(style.Align(style.Stretch)).Key(r.Path).Style(style.Width(style.Fill), style.Padding(8), style.Gap(8), style.Radius(8), style.Align(style.Center))
		if i == q.sel {
			row.Style(style.Background(style.Palette.Accent))
		}
		row.OnClick(a.do(func() { a.chooseQuick(i) }))
		row.Children(func() {
			ui.Text(r.Path).Style(style.Grow(1), style.SingleLine(true))
			for _, cmd := range commands() {
				if commandLabel(cmd.name) == r.Path && cmd.key != "" {
					ui.Text(widget.KeyLabel(cmd.mods, cmd.key)).Style(style.TextColor(theme.Of().Muted))
					break
				}
			}
		})
		return
	}
	dir, name := filepath.Split(filepath.FromSlash(r.Path))
	row := ui.Row().Style(style.Width(style.Fill), style.Padding(5, 8), style.Gap(10), style.Align(style.Center), style.Radius(8))
	if i == q.sel {
		row.Style(style.Background(style.Palette.Accent))
	}
	row.OnClick(a.do(func() { a.chooseQuick(i) }))
	row.Children(func() {
		glyph.File(name, 22)
		ui.Column().Style(style.Grow(1), style.Shrink(1)).Children(func() {
			nameStart := len(r.Path) - len(name)
			widget.HighlightText(name, r.Hits, nameStart, i == q.sel)
			color := theme.Of().Muted
			if i == q.sel {
				color = theme.OnAccentMuted
			}
			widget.HighlightTextStyle(strings.TrimSuffix(filepath.ToSlash(dir), "/"), r.Hits, 0, 11, color)
		})
	})
}
