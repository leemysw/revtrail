// INPUT: 「编辑器和预览」布局下的源码编辑器与 Markdown 预览状态，以及预览各块的位置标记。
// OUTPUT: 两侧滚动同步：滚动一侧，另一侧滚到对应的块（按 GoLand）；只在滚动时逐帧运行。
// POS: Markdown 并排预览的滚动联动。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package mdview

import (
	"math"
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown/parser"
)

const markdownPadTop = 32

// syncIdleFrames is how many frames the sync runs on after either side
// last moved: momentum and smooth scrolls go on after their input.
const syncIdleFrames = 30

// previewMark is where a block of the preview starts: its element, and
// the byte offset of its source. A block's hook runs again whenever its
// end moves, so the offset follows edits above it.
type previewMark struct {
	el    ui.Element
	start int
}

// placed is a mark as the last layout put it: source line, preview y.
type placed struct {
	line, y float32
}

// mark puts a mark of block i at the top of what the block shows.
func (s *State) mark(md *parser.Document, i int) {
	m := &previewMark{el: ui.Box().Style(style.Height(0), style.Width(style.Fill)), start: md.Block(i).Start}
	if s.marks == nil {
		s.marks = map[*previewMark]struct{}{}
	}
	s.marks[m] = struct{}{}
	ui.OnCleanup(func() { delete(s.marks, m) })
}

// lineOf returns the line of byte offset off of the shown text.
func (s *State) lineOf(off int) int {
	if s.lineVer != s.TextVersion || s.lineStarts == nil {
		s.lineVer = s.TextVersion
		s.lineStarts = s.lineStarts[:0]
		for i := 0; i < len(s.Text); {
			j := strings.IndexByte(s.Text[i:], '\n')
			if j < 0 {
				break
			}
			i += j + 1
			s.lineStarts = append(s.lineStarts, i)
		}
	}
	return sort.SearchInts(s.lineStarts, off+1)
}

// track returns the marks as laid out, in order of line and of place,
// ending with the end of the document.
func (s *State) track(lines int) []placed {
	page := s.page.LayoutBounds()
	all := make([]placed, 0, len(s.marks)+1)
	for m := range s.marks {
		r := m.el.LayoutBounds()
		if r.W <= 0 {
			continue
		}
		all = append(all, placed{line: float32(s.lineOf(m.start)), y: r.Y - page.Y})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].line < all[j].line })
	out := all[:0]
	for _, m := range all {
		if n := len(out); n > 0 && (m.line <= out[n-1].line || m.y < out[n-1].y) {
			continue
		}
		out = append(out, m)
	}
	end := placed{line: float32(lines), y: page.H - 64}
	if n := len(out); n == 0 || end.line > out[n-1].line && end.y >= out[n-1].y {
		out = append(out, end)
	}
	return out
}

func interpolate(marks []placed, v float32, from, to func(placed) float32) float32 {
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

// SyncScroll keeps the editor and the preview of the Editor and Preview
// layout scrolled together, whichever side scrolled leading. Call it as
// the layout is made, and KickSync from the editor's input: the sync runs
// frame by frame only while a side moves.
func (s *State) SyncScroll(buf *editor.Buffer, st *editor.State) {
	if s == nil || buf == nil || st == nil {
		return
	}
	s.synced = false
	idle := 0
	loop := ui.OnFrame(func(ui.Frame) bool {
		if s.syncStep(buf, st) {
			idle = 0
		} else {
			idle++
		}
		return idle < syncIdleFrames
	})
	s.kick = func() {
		idle = 0
		loop.Start()
	}
	ui.OnCleanup(func() { s.kick = nil })
	ui.Watch(s.Scroll.Y, func(_, _ float32) { s.KickSync() })
	ui.Watch(st.Version, func(_, _ uint64) { s.KickSync() })
}

// KickSync runs the scroll sync on until both sides rest.
func (s *State) KickSync() {
	if s != nil && s.kick != nil {
		s.kick()
	}
}

// syncStep scrolls the side that did not move to the one that did, and
// reports whether either moved since the last step.
func (s *State) syncStep(buf *editor.Buffer, st *editor.State) bool {
	if len(s.marks) == 0 || s.page == (ui.Element{}) {
		return false
	}
	lines := buf.LineCount()
	marks := s.track(lines)
	srcY, viewY := float32(st.ScrollY()), ui.Untrack(s.Scroll.Y)
	maxY := ui.Untrack(s.Scroll.MaxY)
	if !s.synced {
		s.synced = true
		s.srcY, s.viewY = srcY+1, viewY
	}
	line := func(m placed) float32 { return m.line }
	place := func(m placed) float32 { return m.y }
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
		y = min(max(y, 0), maxY)
		if abs32(y-viewY) > 0.5 {
			s.Scroll.ScrollTo(0, y)
		}
		s.srcY, s.viewY = srcY, y
		return true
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
		}
		s.srcY, s.viewY = float32(st.ScrollY()), viewY
		return true
	}
	return false
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
