// INPUT: 合并窗口的冲突块。
// OUTPUT: 三方合并中间栏的接受 / 忽略 / 重置按钮。
// POS: 合并编辑器的槽位交互。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package mergeui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/locales"
)

func (b block) resolved() bool { return b.done[0] && b.done[1] }

func mergeJoin(first, second string) string {
	if first != "" && second != "" && !strings.HasSuffix(first, "\n") {
		return first + "\n" + second
	}
	return first + second
}

func (w *Window) decide(index, side int, accept, finish bool) {
	defer w.Changed()
	w.syncEdits()
	if w.manual || w.Busy {
		return
	}
	b := &w.blocks[index]
	if b.done[side] {
		return
	}
	source, opposite := b.left, b.right
	if side == 1 {
		source, opposite = opposite, source
	}
	if accept {
		if b.applied {
			source = mergeJoin(w.views[1].Buffer.Slice(b.start, b.end), source)
		}
		w.replaceBlock(index, source)
		b.applied = true
	} else {
		w.goTo(index)
	}
	b.done[side] = true
	if finish || accept && opposite == "" {
		b.done[1-side] = true
	}
}

func (w *Window) resetBlock(index int) {
	defer w.Changed()
	b := &w.blocks[index]
	w.replaceBlock(index, b.base)
	b.done = [2]bool{}
	b.applied = false
}

// renderGutter shows the actions of each block beside pane col, where the
// block shows as the pane scrolls.
func (w *Window) renderGutter(st *editor.State, col int) {
	c := ui.Current()
	width := float32(34)
	if col == 1 {
		width = 18
	}
	pal := theme.Of()
	rail := ui.Box().Key("conflict-actions").Style(s.Width(width), s.NoShrink(true), s.Height(s.Fill), s.Overflow(s.Clip), s.Background(pal.TabBar))
	rail.Children(func() {
		for index := range w.blocks {
			b := &w.blocks[index]
			// place returns the block's top in the pane, and whether it
			// shows.
			place := func() (float32, bool) {
				w.track()
				w.scrolled.Get()
				start, end := b.start, b.end
				if col == 0 {
					start = b.sideStart[0]
					end = start + len(b.left)
				} else if col == 2 {
					start = b.sideStart[1]
					end = start + len(b.right)
				}
				top := float32(st.LineTop(st.Buffer.Pos(start).Line) - st.ScrollY())
				bottom := float32(st.LineTop(st.Buffer.Pos(max(start, end-1)).Line+1) - st.ScrollY())
				height := rail.LayoutBounds().H
				return max(0, top), !(height > 0 && top >= height || bottom <= 0 && top < 0)
			}
			ui.Show(func() bool { _, ok := place(); return ok }, func() { w.gutterRow(c, b, index, col, place) })
		}
	})
}

// gutterRow shows the actions of block index beside pane col, at place.
func (w *Window) gutterRow(c *ui.Context, b *block, index, col int, place func() (float32, bool)) {
	pal := theme.Of()
	row := ui.Row().Style(s.Align(s.Stretch)).Key(index).Style(s.Position(s.Absolute), s.Left(0), s.Top(func() float32 { y, _ := place(); return y }))
	row.ContextMenu(func(menu *ui.Menu) {
		menu.Item(locales.MergeBoth()).Disabled(w.Busy).OnClick(func() {
			w.replaceBlock(index, mergeJoin(b.left, b.right))
			b.done = [2]bool{true, true}
			b.applied = true
			w.Changed()
		})
		menu.Item(locales.MergeResetBlock()).Disabled(w.Busy).OnClick(func() {
			w.resetBlock(index)
		})
	})
	row.Children(func() {
		button := func(icon *ui.SVG, label string, fn func(bool)) {
			tip := fmt.Sprintf(locales.MergeBlockAction(), index+1, label)
			btn := ui.ButtonBase().Key(label).Style(s.Width(17), s.Height(17), s.Align(s.Center), s.Justify(s.Center), s.Radius(3), s.Hover(s.Background(pal.Pill))).
				KeepFocus().Label(tip).Tooltip(tip).Disabled(func() bool { w.track(); return w.Busy })
			btn.Children(func() { glyph.Draw(icon, 12, pal.Text) })
			btn.OnClick(func() { fn(c.Modifiers()&(ui.Cmd|ui.Ctrl) != 0) })
		}
		// What the row shows follows the block's decisions.
		ui.DynamicOn(func() [3]bool { w.track(); return [3]bool{b.resolved(), b.done[0], b.done[1]} }, func(done [3]bool) {
			if col == 1 {
				if done[0] {
					button(glyph.GitDiscard, locales.MergeResetBlock(), func(bool) { w.resetBlock(index) })
				} else {
					button(glyph.Check, locales.MergeResolved(), func(bool) { b.done = [2]bool{true, true}; w.goTo(index) })
				}
				return
			}
			side := col / 2
			if done[1+side] {
				return
			}
			arrow, take, ignore := glyph.Forward, locales.MergeTakeLeft(), locales.MergeIgnoreLeft()
			if side == 1 {
				arrow, take, ignore = glyph.Back, locales.MergeTakeRight(), locales.MergeIgnoreRight()
			}
			button(arrow, take, func(finish bool) { w.decide(index, side, true, finish) })
			button(glyph.Close, ignore, func(finish bool) { w.decide(index, side, false, finish) })
		})
	})
}
