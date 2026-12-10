// INPUT: 项目树行与键入的字符。
// OUTPUT: 项目树中直接键入的快速定位。
// POS: 树内速搜。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/locales"
)

type treeSearch struct {
	query   string
	focus   bool // the field is to take the keys
	pattern *regexp.Regexp
}

func (s *treeSearch) active() bool { return s.pattern != nil || s.focus }

// input takes the text typed in the tree, which begins the search, and
// reports whether it took it.
func (s *treeSearch) input(ev ui.InputEvent) bool {
	if ev.Kind != ui.InputText || strings.TrimSpace(ev.Text) == "" && s.query == "" {
		return false
	}
	s.query += ev.Text
	s.pattern = regexp.MustCompile("(?i)" + regexp.QuoteMeta(s.query))
	s.focus = true
	return true
}

// treeSearchField is the speed search's field in the header, which the
// keys go on to.
func (a *App) treeSearchField() {
	sp := &a.filter.speed
	glyph.Draw(glyph.Search, 13, theme.Of().Muted)
	query := bind(a, &sp.query, nil)
	input := ui.TextInput(query)
	field := input.Key("tree-speed-search").Label(locales.Search()).Style(style.Grow(1), style.MinWidth(0), style.Height(24), style.Padding(0, 6))
	if sp.focus {
		sp.focus = false
		field.AutoFocus()
		n := utf8.RuneCountInString(sp.query)
		input.SetTextSelection(n, n)
	}
	input.OnChange(a.do(func() {
		if sp.query == "" {
			*sp = treeSearch{}
			a.filter.toList = true
			return
		}
		sp.pattern = regexp.MustCompile("(?i)" + regexp.QuoteMeta(sp.query))
		a.selectTreeMatch(0)
	}))
	field.OnFocus(func(in bool) {
		if !in {
			a.do(func() { a.filter.speed = treeSearch{} })()
		}
	})
	field.OnKey(func(k ui.KeyEvent) bool {
		if k.Mods != 0 {
			return false
		}
		switch k.Key {
		case ui.KeyDown:
			a.do(func() { a.selectTreeMatch(1) })()
		case ui.KeyUp:
			a.do(func() { a.selectTreeMatch(-1) })()
		case ui.KeyEnter:
			a.do(func() {
				if !a.selectTreeMatch(0) {
					return
				}
				path := a.tree.Cur.Peek()
				a.filter.speed = treeSearch{}
				a.filter.toList = true
				if a.isTreeDir(path) {
					a.tree.Open.Add(path)
				} else {
					a.openFromTree(path)
				}
			})()
		default:
			return false
		}
		return true
	})
}

// Match only rows visible in the tree's current expansion state.
func (a *App) selectTreeMatch(direction int) bool {
	items := a.treeItems()
	n := len(items)
	start := slices.Index(items, a.tree.Cur.Peek())
	step := direction
	if step == 0 {
		start = max(0, start)
		step = 1
	} else {
		start += step
	}
	for i := range n {
		idx := ((start+i*step)%n + n) % n
		path := items[idx]
		if !isPlaceholder(path) && a.filter.speed.pattern.MatchString(filepath.Base(path)) {
			a.chooseInTree(path)
			if a.tree.list != nil {
				a.tree.list.ScrollTo(idx, 0)
			}
			return true
		}
	}
	return false
}

func (s *treeSearch) filename(name string) ui.Element {
	if s.pattern == nil {
		return ui.Text(name)
	}
	var spans []ui.Span
	at := 0
	for _, match := range s.pattern.FindAllStringIndex(name, -1) {
		spans = append(spans, ui.Span{Text: name[at:match[0]]}, ui.Span{Text: name[match[0]:match[1]], Style: style.Of(style.Background(theme.Of().Match), style.FontWeight(600))})
		at = match[1]
	}
	if at == 0 {
		return ui.Text(name)
	}
	return ui.Spans(append(spans, ui.Span{Text: name[at:]}))
}
