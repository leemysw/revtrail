// INPUT: mygo/ui 的分栏控件。
// OUTPUT: SplitPanes：分隔条用面板边界色（theme 的 Hairline）、两侧内容仍用窗口主题的分栏；SplitPanesLine：分隔条用指定颜色。
// POS: 界面分栏的统一样式。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package widget

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/theme"
)

// SplitPanes is a split whose divider is the panels' boundary color
// (theme's Hairline), dark as GoLand's; the panes keep the window's
// theme. size is the split's, as split takes it.
func SplitPanes(split func(*ui.Signal[float32], func(), func()) *ui.SplitElement, size *ui.Signal[float32], first, second func()) ui.Element {
	return SplitPanesLine(theme.Of().Hairline, split, size, first, second)
}

// SplitPanesLine is SplitPanes with the divider in line: inside an
// editor, whose background is the boundary color in the dark appearance,
// GoLand draws the separator color instead.
func SplitPanesLine(line s.Color, split func(*ui.Signal[float32], func(), func()) *ui.SplitElement, size *ui.Signal[float32], first, second func()) ui.Element {
	win := ui.Current()
	// Capture the enclosing theme eagerly before entering the divider's
	// ui.Themed scope (NewMemo is lazy); otherwise calling win.Theme() inside
	// box.Children resolves to divider's own theme (where Accent is the
	// hairline gray) and washes out primary buttons and overlays inside panes.
	outer := ui.NewMemo(win.Theme)
	_ = outer.Peek()
	// MyGo draws the divider in Border, and in Accent while held or
	// hovered: both are the line, as GoLand's dividers do not light up.
	// The split goes in a theme of its own for it, and each pane back in
	// the window's.
	divider := func() *ui.Theme {
		t := *outer.Get()
		l := t.Resolve(line)
		t.Border, t.Accent = l, l
		return &t
	}
	pane := func(body func()) func() {
		return func() {
			ui.Themed(outer).Style(fill, s.Background(s.Transparent)).Children(body)
		}
	}
	box := ui.Themed(divider).Style(s.Background(s.Transparent))
	box.Children(func() { split(size, pane(first), pane(second)).Style(fill) })
	return box
}

var fill = s.Of(s.Width(s.Fill), s.Height(s.Fill))
