// INPUT: 「编辑器和预览」布局下的源码编辑器与 Markdown 预览状态，以及上一帧各块的位置。
// OUTPUT: 两侧滚动同步：滚动一侧，另一侧滚到对应的块（按 GoLand）。
// POS: Markdown 并排预览的滚动联动。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package mdview

import (
	"math"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

const markdownPadTop = 32

type previewMark struct {
	line, y float32
}

func (s *State) startFrame() {
	if len(s.marks) > 0 {
		s.shown, s.marks = s.marks, s.shown[:0]
	}
	s.lineOff, s.line = 0, 0
	s.inDetails, s.folded = false, false
}

func (s *State) mark(c *ui.Context, src string, start int) {
	r := ui.Box(c).Height(0).FillWidth().LayoutBounds()
	if start < s.lineOff {
		s.lineOff, s.line = 0, 0
	}
	start = min(start, len(src))
	s.line += strings.Count(src[s.lineOff:start], "\n")
	s.lineOff = start
	if r.W <= 0 || s.page.H <= 0 {
		return
	}
	s.marks = append(s.marks, previewMark{line: float32(s.line), y: r.Y - s.page.Y})
}

func (s *State) track(lines int) []previewMark {
	out := make([]previewMark, 0, len(s.shown)+1)
	for _, m := range s.shown {
		if n := len(out); n > 0 && (m.line <= out[n-1].line || m.y < out[n-1].y) {
			continue
		}
		out = append(out, m)
	}
	end := previewMark{line: float32(lines), y: s.page.H - 64}
	if n := len(out); n == 0 || end.line > out[n-1].line && end.y >= out[n-1].y {
		out = append(out, end)
	}
	return out
}

func interpolate(marks []previewMark, v float32, from, to func(previewMark) float32) float32 {
	if v <= from(marks[0]) {
		return to(marks[0])
	}
	for i := 1; i < len(marks); i++ {
		a, b := marks[i-1], marks[i]
		if v < from(b) {
			span := from(b) - from(a)
			if span <= 0 {
				return to(a)
			}
			return to(a) + (v-from(a))/span*(to(b)-to(a))
		}
	}
	return to(marks[len(marks)-1])
}

// SyncScroll scrolls one side of the Editor and Preview layout to match the
// other, with whichever side scrolled since the last frame leading.
func (s *State) SyncScroll(c *ui.Context, buf *editor.Buffer, st *editor.State) {
	if s == nil || len(s.shown) == 0 || buf == nil || st == nil {
		return
	}
	lines := buf.LineCount()
	marks := s.track(lines)
	srcY, viewY := float32(st.ScrollY()), s.Scroll.Y
	if !s.synced {
		s.synced = true
		s.srcY, s.viewY = srcY+1, viewY
	}
	line := func(m previewMark) float32 { return m.line }
	place := func(m previewMark) float32 { return m.y }
	switch {
	case abs32(srcY-s.srcY) > 0.5:
		l := sort.Search(lines, func(i int) bool { return st.LineTop(i) > float64(srcY) }) - 1
		l = max(l, 0)
		top, next := st.LineTop(l), st.LineTop(min(l+1, lines))
		at := float32(l)
		if next > top {
			at += float32((float64(srcY) - top) / (next - top))
		}
		y := interpolate(marks, at, line, place) - markdownPadTop
		y = min(max(y, 0), s.Scroll.MaxY)
		if abs32(y-viewY) > 0.5 {
			s.Scroll.Y = y
			c.Invalidate()
		}
		s.srcY, s.viewY = srcY, y
	case abs32(viewY-s.viewY) > 0.5:
		at := interpolate(marks, viewY+markdownPadTop, place, line)
		l := min(int(at), max(lines-1, 0))
		top, next := st.LineTop(l), st.LineTop(min(l+1, lines))
		y := top + float64(at-float32(l))*(next-top)
		if viewY <= 0 {
			y = 0
		}
		if math.Abs(y-float64(srcY)) > 0.5 {
			st.SetScrollY(y)
			c.Invalidate()
		}
		s.srcY, s.viewY = float32(st.ScrollY()), viewY
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
