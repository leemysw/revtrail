// INPUT: search 包的匹配结果与查找选项。
// OUTPUT: Find in Files 弹窗的结果列表、摘要与所选结果所在文件的只读预览（findPreview）。
// POS: 全局文本搜索的界面层。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/glyph"
	"revtrail/internal/search"
	"revtrail/internal/syntax"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

func (a *App) workspaceSearch() {
	f := &a.find
	pal := theme.Of()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Height(36), s.Width(s.Fill), s.Padding(0, 12), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(locales.FindFilesTitle()).Style(s.FontWeight(s.Bold), s.SingleLine(true))
			a.findSummary()
			ui.Box().Style(s.Grow(1))
			ui.Checkbox(bind(a, &f.maskEnabled, func() {
				f.opts.Include = ""
				if f.maskEnabled {
					f.opts.Include = f.mask
				}
				a.runFind()
			}), locales.FindMask()).KeepFocus()
			ui.TextInput(bind(a, &f.mask, func() {
				f.opts.Include = f.mask
				a.findSoon()
			})).Placeholder("*.go").Style(s.Width(80)).Label(locales.MsgIncludeGoCmd()).Disabled(a.flag(func() bool { return !f.maskEnabled }))
			filterOption(locales.MsgFilters(), locales.MsgFilesToIncludeAndExclude(), a.flag(func() bool { return f.showFilters || f.opts.Exclude != "" })).Style(s.FontSize(widget.FontSize(12))).OnClick(a.do(func() {
				f.showFilters = !f.showFilters
			}))
		})
		bar := ui.Row().Style(s.AlignSelf(s.Stretch), s.Height(34), s.Margin(0, 8), s.Padding(0, 6), s.Gap(2), s.Align(s.Center), s.Radius(4), s.BorderWidth(1), s.BorderColor(pal.PopoverEdge),
			s.FocusWithin(s.BorderWidth(2), s.BorderColor(s.Palette.Accent)))
		bar.Children(func() {
			glyph.Draw(glyph.Search, 15, pal.Muted)
			in := ui.TextInput(bind(a, &f.opts.Query, a.findSoon)).Placeholder(locales.Search())
			in.OnSubmit(a.do(a.openFindSelection))
			in.OnTextKey(func(k ui.TextKey) bool {
				if k.Mods != 0 || len(f.results) == 0 || k.Key != ui.KeyDown && k.Key != ui.KeyUp {
					return false
				}
				a.do(func() {
					if k.Key == ui.KeyDown {
						f.row = min(f.row+1, len(f.results)-1)
					} else {
						f.row = max(f.row-1, 0)
					}
					if f.list != nil {
						f.list.ScrollTo(f.row, s.Center)
					}
				})()
				return true
			})
			in.Label(locales.MsgFindInWorkspace()).Ref(&f.field).Style(s.Grow(1), s.Shrink(1), s.Background(s.Transparent), s.BorderWidth(0))
			ui.Watch(a.flag(func() bool { return f.focus }), func(focus, _ bool) {
				if focus {
					f.focus = false
					f.field.Focus()
				}
			})
			ui.Show(a.flag(func() bool { return f.opts.Query != "" }), func() {
				widget.GlyphButton(glyph.Close, locales.MsgClear(), locales.MsgClear(), false, false).OnClick(a.do(func() {
					f.opts.Query = ""
					a.runFind()
					f.field.Focus()
				}))
			})
			for _, opt := range []struct {
				label, tip string
				value      *bool
			}{
				{"Cc", locales.MsgMatchCase(), &f.opts.CaseSensitive}, {"W", locales.MsgMatchWholeWords(), &f.opts.WholeWord}, {".*", locales.MsgRegularExpression(), &f.opts.Regexp},
			} {
				filterOption(opt.label, opt.tip, a.flag(func() bool { return *opt.value })).Style(s.FontSize(widget.FontSize(12))).OnClick(a.do(func() {
					*opt.value = !*opt.value
					a.runFind()
				}))
			}
		})
		a.findScopeBar()
		ui.Show(a.flag(func() bool { return f.showFilters }), func() {
			ui.TextInput(bind(a, &f.opts.Exclude, a.findSoon)).Placeholder(locales.MsgExcludeTestGo()).Style(s.Margin(0, 10, 4, 10), s.AlignSelf(s.Stretch))
		})
		results := func() []findLine { a.track(); return f.results }
		f.list = ui.List(results, findLine.key, func(line findLine, r ui.ListRow) {
			// The file's name and line, as IntelliJ's; its path in the tooltip.
			loc := fmt.Sprintf("%s %d", filepath.Base(line.path), line.matches[0].Line+1)
			chosen := a.flag(func() bool { return r.Index() == f.row })
			row := ui.Row().Style(s.Width(s.Fill), s.Height(23), s.Radius(4), s.Gap(10), s.Padding(0, 8), s.Align(s.Center), s.When(chosen, s.Background(pal.ListSelection))).Tooltip(filepath.ToSlash(workspace.RelPath(a.root, line.path)))
			row.OnClick(a.do(func() { f.row = r.Index() }))
			row.Children(func() {
				line.snippet().Style(s.Grow(1), s.Shrink(1))
				ui.Text(loc).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted), s.SingleLine(true), s.MaxWidth(s.Percent(44)))
			})
		}).Style(s.Grow(1), s.Width(s.Fill), s.Padding(0, 8)).Label(locales.MsgFindResults())
		f.list.OnActivate(func(line findLine) {
			a.do(func() {
				if i := slices.IndexFunc(f.results, func(l findLine) bool { return l.key() == line.key() }); i >= 0 {
					f.row = i
				}
				a.openFindSelection()
			})()
		})
		a.sync(a.syncFindPreview)
		on(a, func() string {
			if f.row >= 0 && f.row < len(f.results) {
				return f.results[f.row].path
			}
			return ""
		}, func(path string) {
			if path == "" {
				return
			}
			ui.Box().Style(s.Height(1), s.Width(s.Fill), s.Background(pal.Separator))
			ui.Row().Style(s.Height(30), s.Padding(0, 12), s.Gap(6), s.Align(s.Center)).Children(func() {
				glyph.File(filepath.Base(path), 14)
				ui.Text(filepath.ToSlash(workspace.RelPath(a.root, path))).Style(s.FontSize(widget.FontSize(12)), s.SingleLine(true), s.Shrink(1)).Tooltip(path)
			})
			on(a, func() *editor.State { return f.preview.ed }, func(ed *editor.State) {
				if ed == nil {
					ui.Text(a.text(func() string {
						if f.preview.failed {
							return locales.FindPreviewUnavailable()
						}
						return ""
					})).Style(s.Height(findPreviewHeight), s.Padding(12), s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted))
					return
				}
				editor.View(ed).Style(s.Width(s.Fill), s.Height(findPreviewHeight)).Label(locales.FindPreview())
			})
		})
	})
}

// findPreviewHeight is the height of Find in Files' preview.
const findPreviewHeight = 220

// findPreview is IntelliJ's preview under Find in Files' results: the
// chosen result's file, read-only, at the line with its matches marked.
type findPreview struct {
	path   string // the file shown, or being read
	key    string // the result the editor is at
	ed     *editor.State
	failed bool // the file could not be read as text
}

// syncFindPreview follows the chosen result: another file is read from
// disk in the background, as ripgrep searched it, so its lines are the
// matches'; another line of the file moves the editor there.
func (a *App) syncFindPreview() {
	f := &a.find
	if !f.open || f.row < 0 || f.row >= len(f.results) {
		return
	}
	line := f.results[f.row]
	p := &f.preview
	if p.path != line.path {
		*p = findPreview{path: line.path}
		path := line.path
		go func() {
			file, err := workspace.ReadFile(path)
			a.post.Post(func() {
				if a.find.preview.path != path || a.find.preview.ed != nil {
					return
				}
				if err != nil || file.Kind != workspace.Text {
					a.find.preview.failed = true
					return
				}
				a.showFindPreview(path, file.Text)
			})
		}()
	}
	if p.ed != nil && p.key != line.key() {
		a.pointFindPreview(line)
	}
}

// showFindPreview makes the preview's editor of path's text.
func (a *App) showFindPreview(path, text string) {
	buf := editor.NewBuffer(text)
	buf.SetLanguage(syntax.For(path))
	ed := &editor.State{Buffer: buf, ReadOnly: true, Label: locales.FindPreview(), Theme: a.edTheme}
	a.applyEditorPrefs(ed)
	a.find.preview.ed = ed
	if f := &a.find; f.row >= 0 && f.row < len(f.results) && f.results[f.row].path == path {
		a.pointFindPreview(f.results[f.row])
	}
}

// pointFindPreview moves the preview to line, its matches marked as the
// editor's search marks them.
func (a *App) pointFindPreview(line findLine) {
	p := &a.find.preview
	buf := p.ed.Buffer
	n := buf.LineCount()
	at := min(line.matches[0].Line, n-1)
	var marks []editor.TextBackground
	for _, m := range line.matches {
		if m.Line < n {
			marks = append(marks, editor.TextBackground{Start: buf.Offset(editor.Pos{Line: m.Line, Col: m.Col}), End: buf.Offset(editor.Pos{Line: m.Line, Col: m.End}), Color: a.colors().Match})
		}
	}
	p.ed.LineBackgrounds = []editor.LineBackground{{First: at, Last: at, Color: a.colors().Pill}}
	p.ed.TextBackgrounds = marks
	p.ed.GoTo(editor.Pos{Line: at, Col: line.matches[0].Col})
	p.key = line.key()
}

// key tells a result line from the others: its file and line.
func (line findLine) key() string {
	return line.path + ":" + strconv.Itoa(line.matches[0].Line)
}

func filterOption[A s.BoolValue](label, tip string, active A) ui.Element {
	b := ui.ButtonBase().Label(tip).Tooltip(tip).KeepFocus().Style(s.Padding(3, 6), s.Radius(4), s.Hover(s.Background(theme.Of().Pill)), s.When(active, s.Background(theme.Of().SelectedRow)))
	b.Children(func() { ui.Text(label).Style(s.SingleLine(true)) })
	return b
}

func (line findLine) snippet() ui.Element {
	first := line.matches[0]
	start := first.Col - first.PreStart
	last := 0
	var spans []ui.Span
	for _, m := range line.matches {
		from, to := m.Col-start, m.End-start
		spans = append(spans, ui.Span{Text: first.Preview[last:from]}, ui.Span{Text: first.Preview[from:to], Style: s.Of(s.Background(theme.Of().Match), s.Radius(2), s.FontWeight(600))})
		last = to
	}
	spans = append(spans, ui.Span{Text: first.Preview[last:]})
	return ui.Spans(spans).Style(s.FontSize(widget.FontSize(12)), s.SingleLine(true), s.Overflow(s.ClipX))
}

func (a *App) findSummary() {
	f := &a.find
	type summary struct {
		msg string
		err bool
	}
	sum := func() summary {
		a.track()
		switch {
		case f.err == search.ErrNoRipgrep:
			return summary{search.InstallHint(), true}
		case f.err != nil:
			return summary{f.err.Error(), true}
		case f.running && f.stats.Matches == 0:
			return summary{msg: locales.FindSearching()}
		case strings.TrimSpace(f.ran.Query) == "":
			return summary{}
		case f.stats.Matches == 0:
			return summary{msg: locales.MsgNoMatches()}
		}
		msg := locales.FindCount(strconv.Itoa(f.stats.Matches), strconv.Itoa(f.stats.Files))
		if f.stats.Truncated {
			msg += " · " + locales.FindLimit()
		}
		return summary{msg: msg}
	}
	msg := func() string { return sum().msg }
	ui.Text(msg).Style(s.FontSize(widget.FontSize(11)), s.TextColor(theme.Of().Muted), s.When(func() bool { return sum().err }, s.TextColor(theme.Of().Err)), s.SingleLine(true), s.Shrink(1)).TooltipTruncated()
}
