// INPUT: git.MergeFile 的三方内容与宿主回调 Host。
// OUTPUT: Window 三方合并冲突解决器状态（变化经 Changed 通知界面）、冲突块追踪、结果序列化与三栏模态面板（三栏同步滚动）。
// POS: Resolve Conflicts 的独立 UI 包。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package mergeui

import (
	"bytes"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/git"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// Host binds mergeui to the enclosing app's editor factory, confirmation
// dialog, and apply/close lifecycle.
type Host struct {
	NewEditor func(path, text string, readOnly bool) *editor.State
	Confirm   func(message string, run func())
	Leave     func(done func())
	Apply     func()
}

type block struct {
	left, right, base string
	start, end        int
	sideStart         [2]int
	done              [2]bool
	applied           bool
}

// Window holds the state of an open three-way merge conflict resolution modal.
type Window struct {
	ancestor                *editor.State
	showBase                bool
	Root, Path, Choice, Err string
	File                    *git.MergeFile
	blocks                  []block
	views                   [3]*editor.State
	active                  int
	lastText                string
	version                 uint64
	manual, Busy            bool
	gen                     int                // counts InitText: the panes are made anew
	rev                     *ui.Signal[uint64] // changes with the state (Changed)
	scrolled                *ui.Signal[uint64] // changes as the panes scroll
	kick                    func()             // runs the scroll sync on
}

// NewWindow creates a merge window ready to receive git.ReadMerge output.
func NewWindow(root, path string) *Window {
	return &Window{Root: root, Path: path, Choice: "result", rev: ui.NewSignal(uint64(0)), scrolled: ui.NewSignal(uint64(0))}
}

// Changed tells the view the window's state changed: call it after
// setting its fields (Err, Busy, Choice).
func (w *Window) Changed() {
	w.rev.Update(func(v uint64) uint64 { return v + 1 })
	if w.kick != nil {
		w.kick()
	}
}

// track reads the window's state, so that what calls it follows it.
func (w *Window) track() { w.rev.Get() }

// SetLoaded installs the loaded MergeFile into w and initializes its editors.
func (w *Window) SetLoaded(file *git.MergeFile, newEditor func(path, text string, readOnly bool) *editor.State) {
	defer w.Changed()
	w.File = file
	if !file.Text {
		w.Choice = ""
		return
	}
	w.InitText(newEditor)
	if file.Edited {
		w.views[1] = newEditor(w.Path, file.Working, false)
		w.manual = true
		w.remember()
	}
}

// InitText resets the three panes and conflict blocks from w.File.
func (w *Window) InitText(newEditor func(path, text string, readOnly bool) *editor.State) {
	defer w.Changed()
	w.gen++
	path, file := w.Path, w.File
	w.manual, w.active, w.blocks = false, 0, nil
	w.showBase = false
	w.views[0], w.views[2] = newEditor(path, file.Left.Text, true), newEditor(path, file.Right.Text, true)
	var text strings.Builder
	var projections [2]strings.Builder
	for _, part := range file.Parts {
		if !part.Conflict {
			common := strings.ReplaceAll(part.Common, "\r\n", "\n")
			text.WriteString(common)
			for i := range projections {
				projections[i].WriteString(common)
			}
			continue
		}
		b := block{left: strings.ReplaceAll(part.Left, "\r\n", "\n"), right: strings.ReplaceAll(part.Right, "\r\n", "\n"), start: text.Len()}
		b.base = strings.ReplaceAll(part.Base, "\r\n", "\n")
		text.WriteString(b.base)
		b.end = text.Len()
		for side, fragment := range []string{b.left, b.right} {
			b.sideStart[side] = projections[side].Len()
			projections[side].WriteString(fragment)
		}
		w.blocks = append(w.blocks, b)
	}
	for side, col := range []int{0, 2} {
		projected := editor.NewBuffer(projections[side].String())
		source := w.views[col].Buffer
		d := editor.DiffState{Old: projected, New: source, ContextLines: -1}
		hunks := d.Hunks()
		h := 0
		delta := 0
		for i := range w.blocks {
			line := projected.Pos(w.blocks[i].sideStart[side]).Line
			for h < len(hunks) && hunks[h].OldEnd <= line {
				delta = hunks[h].NewEnd - hunks[h].OldEnd
				h++
			}
			mapped := line + delta
			if h < len(hunks) && line >= hunks[h].OldStart {
				mapped = hunks[h].NewStart
			}
			w.blocks[i].sideStart[side] = source.Offset(editor.Pos{Line: mapped})
		}
	}
	w.views[1] = newEditor(path, text.String(), false)
	if strings.Contains(file.Left.Text, "\r\n") {
		w.views[1].Buffer.SetLineEnding("\r\n")
	}
	w.remember()
	if len(w.blocks) > 0 {
		w.goTo(0)
	}
}

// Dirty reports whether the user has made any merge decision or edited the result.
func (w *Window) Dirty() bool {
	dirty := w.Choice == "left" || w.Choice == "right"
	for _, b := range w.blocks {
		dirty = dirty || b.done[0] || b.done[1]
	}
	if w.views[1] != nil {
		dirty = dirty || w.views[1].Buffer.Modified()
	}
	return dirty
}

// ResultText returns the text to write when w.Choice == "result".
func (w *Window) ResultText() string {
	if w.Choice != "result" || w.views[1] == nil {
		return ""
	}
	var out bytes.Buffer
	w.views[1].Buffer.WriteTo(&out)
	return out.String()
}

func (w *Window) remember() {
	b := w.views[1].Buffer
	w.version, w.lastText = b.Version(), b.String()
}

func (w *Window) syncEdits() {
	b := w.views[1].Buffer
	if b.Version() == w.version {
		return
	}
	old := w.lastText
	w.remember()
	now := w.lastText
	if w.manual {
		return
	}
	lo := 0
	for lo < len(old) && lo < len(now) && old[lo] == now[lo] {
		lo++
	}
	end, next := len(old), len(now)
	for end > lo && next > lo && old[end-1] == now[next-1] {
		end--
		next--
	}
	delta := len(now) - len(old)
	for i := range w.blocks {
		c := &w.blocks[i]
		switch {
		case lo >= c.start && end <= c.end:
			c.done = [2]bool{}
			c.applied = false
			c.end += delta
		case end <= c.start:
			c.start += delta
			c.end += delta
		case lo >= c.end:
		default:
			w.manual = true
			return
		}
	}
}

func (w *Window) goTo(i int) {
	defer w.Changed()
	w.active = i
	b := w.blocks[i]
	w.views[0].Select(b.sideStart[0], b.sideStart[0]+len(b.left))
	w.views[1].Select(b.start, b.end)
	w.views[2].Select(b.sideStart[1], b.sideStart[1]+len(b.right))
}

func (w *Window) replaceBlock(index int, text string) {
	defer w.Changed()
	b := &w.blocks[index]
	delta := len(text) - (b.end - b.start)
	w.views[1].Buffer.Edit(editor.Edit{Start: b.start, End: b.end, Text: text})
	b.end = b.start + len(text)
	for i := index + 1; i < len(w.blocks); i++ {
		w.blocks[i].start += delta
		w.blocks[i].end += delta
	}
	w.remember()
	w.goTo(index)
}

// View renders the three-way merge modal overlay: make it inside a
// ui.Show of the window. edTheme is the editors' theme, and hasConfirm
// whether a confirmation shows over the window.
func (w *Window) View(topOffset float32, edTheme func() *editor.Theme, hasConfirm func() bool, host Host) {
	pal := theme.Of()
	ui.Overlay(func() {
		frame := ui.Column().Key(w).Style(style.Position(style.Absolute), style.Left(8), style.Right(8), style.Top(topOffset), style.Bottom(8), style.Radius(7), style.BorderWidth(1), style.BorderColor(pal.PopoverEdge), style.Background(pal.Editor)).Modal()
		frame.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(34), style.Padding(0, 10), style.Gap(8), style.Align(style.Center), style.Background(pal.Toolbar)).Children(func() {
				ui.Text(locales.MergeTitle()).Style(style.FontWeight(style.Bold))
				ui.Text(w.Path).Style(style.SingleLine(true), style.Ellipsis("…"), style.Grow(1))
				ui.Show(func() bool { w.track(); return len(w.blocks) > 0 && !w.manual }, func() {
					widget.GlyphButton(glyph.Back, locales.MergePrev(), locales.MergePrev(), false, func() bool { w.track(); return w.active == 0 }).
						OnClick(func() { w.goTo(w.active - 1) })
					ui.Text(func() string { w.track(); return fmt.Sprintf("%d / %d", w.active+1, len(w.blocks)) })
					widget.GlyphButton(glyph.Forward, locales.MergeNext(), locales.MergeNext(), false, func() bool { w.track(); return w.active+1 >= len(w.blocks) }).
						OnClick(func() { w.goTo(w.active + 1) })
				})
			})
			ui.Show(func() bool { w.track(); return w.Err != "" }, func() {
				ui.Text(func() string { w.track(); return w.Err }).Style(style.Width(style.Fill), style.TextColor(pal.Err), style.Padding(6))
			})
			type shape struct {
				kind             int // 0 loading, 1 binary, 2 text
				manual, showBase bool
				gen              int
			}
			ui.DynamicOn(func() shape {
				w.track()
				switch {
				case w.File == nil:
					return shape{}
				case !w.File.Text:
					return shape{kind: 1}
				}
				return shape{2, w.manual, w.showBase, w.gen}
			}, func(sh shape) {
				switch sh.kind {
				case 0:
					ui.Column().Style(style.Grow(1), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
						ui.Show(func() bool { w.track(); return w.Err == "" }, func() { ui.Spinner() })
					})
				case 1:
					ui.Row().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
						for i, s := range []git.MergeStage{w.File.Left, w.File.Right} {
							key, label := "left", locales.MergeYours()
							if i == 1 {
								key, label = "right", locales.MergeTheirs()
							}
							if s.Blob == "" {
								label += " · " + locales.MergeDeleted()
							}
							ui.Button(func() string {
								w.track()
								if w.Choice == key {
									return "✓ " + label
								}
								return label
							}).Disabled(func() bool { w.track(); return w.Busy }).OnClick(func() { w.Choice = key; w.Changed() })
						}
					})
				default:
					w.renderPanes(edTheme, host)
				}
			})
			w.renderFooter(host)
		})
		frame.OverlayShortcut(0, ui.KeyEscape, func() {
			if !w.Busy && (hasConfirm == nil || !hasConfirm()) {
				host.Leave(nil)
			}
		})
	})
}

func (w *Window) renderPanes(edTheme func() *editor.Theme, host Host) {
	w.syncEdits()
	views := w.views
	if w.showBase {
		views[1] = w.ancestor
	}
	var eds [3]ui.Element
	ui.Row().Style(style.Align(style.Stretch), style.Grow(1), style.Width(style.Fill)).Children(func() {
		for i, label := range []string{locales.MergeYours(), locales.MergeResult(), locales.MergeTheirs()} {
			pal := theme.Of()
			ui.Column().Key(i).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill), style.BorderColor(pal.Hairline), style.BorderWidth(0, 1, 0, 0)).Children(func() {
				ui.Row().Style(style.Width(style.Fill), style.Height(32), style.Padding(0, 6), style.Gap(4), style.Align(style.Center), style.Background(pal.TabBar)).Children(func() {
					if i == 1 && w.showBase {
						label = locales.MergeBase()
					}
					ui.Text(label).Style(style.FontWeight(style.Bold), style.Grow(1))
					if i == 1 && w.File.Base.Blob != "" {
						toggle := locales.MergeBase()
						if w.showBase {
							toggle = locales.MergeResult()
						}
						ui.Button(toggle).OnClick(func() {
							if w.ancestor == nil {
								w.ancestor = host.NewEditor(w.Path, w.File.Base.Text, true)
							}
							w.showBase = !w.showBase
							w.Changed()
						})
					}
				})
				ui.Row().Style(style.Align(style.Stretch), style.Grow(1), style.Width(style.Fill)).Children(func() {
					if !w.manual && !w.showBase && i != 0 {
						w.renderGutter(views[i], i)
					}
					st := views[i]
					readOnly := func() bool { w.track(); return i != 1 || w.showBase || w.Busy }
					st.ReadOnly = ui.Untrack(readOnly)
					st.Refresh()
					ui.Watch(readOnly, func(v, _ bool) {
						st.ReadOnly = v
						st.Refresh()
					})
					eds[i] = editor.View(st).Key(st).Style(style.Grow(1), style.MinWidth(0), style.Height(style.Fill))
					if !w.manual && !(w.showBase && i == 1) {
						w.drawHighlights(eds[i], st, i, edTheme)
					}
					if !w.manual && !w.showBase && i == 0 {
						w.renderGutter(st, i)
					}
				})
			})
		}
	})
	// The result's edits move the blocks after them.
	ui.Watch(w.views[1].Version, func(_, _ uint64) {
		w.syncEdits()
		w.Changed()
	})
	w.followScroll(views, eds)
}

// followScroll scrolls the panes together, frame by frame while one of
// them moves, as their input and the window's changes start it.
func (w *Window) followScroll(views [3]*editor.State, eds [3]ui.Element) {
	var before [3]float64
	for i, st := range views {
		before[i] = st.ScrollY()
	}
	idle, first := 0, true
	loop := ui.OnFrame(func(ui.Frame) bool {
		moved := first
		first = false
		for i, st := range views {
			if delta := st.ScrollY() - before[i]; delta != 0 {
				for j, other := range views {
					if j != i {
						other.SetScrollY(before[j] + delta)
					}
				}
				moved = true
				break
			}
		}
		for i, st := range views {
			before[i] = st.ScrollY()
		}
		if moved {
			idle = 0
			w.scrolled.Update(func(v uint64) uint64 { return v + 1 })
			for _, ed := range eds {
				ed.Repaint()
			}
		} else {
			idle++
		}
		return idle < 30
	})
	w.kick = func() {
		idle = 0
		loop.Start()
	}
	ui.OnCleanup(func() { w.kick = nil })
	for _, st := range views {
		prev := st.OnInput
		st.OnInput = func(ev editor.InputEvent) bool {
			if w.kick != nil {
				w.kick()
			}
			return prev != nil && prev(ev)
		}
		st.Refresh()
		ui.OnCleanup(func() { st.OnInput = prev })
	}
}

func (w *Window) drawHighlights(ed ui.Element, st *editor.State, col int, edTheme func() *editor.Theme) {
	ed.DrawOver(func(p *ui.Painter, r ui.Rect) {
		th := edTheme()
		p.Clip(r, 0, func() {
			for _, b := range w.blocks {
				start, end := b.start, b.end
				if col == 0 {
					start = b.sideStart[0]
					end = start + len(b.left)
				} else if col == 2 {
					start = b.sideStart[1]
					end = start + len(b.right)
				}
				line := st.Buffer.Pos(start).Line
				last := st.Buffer.Pos(max(start, end-1)).Line
				y := r.Y + float32(st.LineTop(line)-st.ScrollY())
				h := max(float32(2), float32(st.LineTop(last+1)-st.LineTop(line)))
				if y+h < r.Y || y > r.Y+r.H {
					continue
				}
				tint := th.Deleted
				if b.resolved() || col == 0 && b.done[0] || col == 2 && b.done[1] {
					tint = th.Added
				}
				p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: h}, tint.Alpha(.13), 0)
				p.Fill(ui.Rect{X: r.X, Y: y, W: 2, H: h}, tint.Alpha(.85), 0)
			}
		})
	})
	// Paint again as the blocks change.
	ui.Effect(func() {
		w.track()
		ed.Repaint()
	})
}

// remaining returns how many blocks are still to resolve.
func (w *Window) remaining() int {
	n := 0
	for _, b := range w.blocks {
		if !b.resolved() {
			n++
		}
	}
	return n
}

func (w *Window) renderFooter(host Host) {
	pal := theme.Of()
	busy := func() bool { w.track(); return w.Busy }
	ui.Row().Style(style.Width(style.Fill), style.MinHeight(38), style.Padding(5, 8), style.Gap(6), style.Align(style.Center), style.Wrap(true), style.Background(pal.Toolbar)).Children(func() {
		ui.Show(func() bool { w.track(); return w.File != nil && w.File.Text }, func() {
			ui.Show(func() bool { w.track(); return !w.manual && len(w.blocks) > 0 }, func() {
				ui.Text(func() string { w.track(); return fmt.Sprintf(locales.MergeRemaining(), w.remaining()) }).Style(style.TextColor(pal.Muted))
			})
			ui.Button(locales.MergeFileActions()).Disabled(busy).Menu(func(menu *ui.Menu) {
				menu.Item(locales.MergeRestart()).OnClick(func() {
					host.Confirm(locales.MergeRestart(), func() { w.InitText(host.NewEditor) })
				})
				menu.Item(locales.MergeWorking()).OnClick(func() {
					host.Confirm(locales.MergeWorking(), func() {
						w.manual = true
						w.views[1].Buffer.Set(strings.ReplaceAll(w.File.Working, "\r\n", "\n"))
						w.Changed()
					})
				})
				for i, label := range []string{locales.MergeWholeLeft(), locales.MergeWholeRight()} {
					menu.Item(label).OnClick(func() {
						host.Confirm(label, func() {
							if i == 0 {
								w.Choice = "left"
							} else {
								w.Choice = "right"
							}
							w.Changed()
							host.Apply()
						})
					})
				}
			})
		})
		ui.Box().Style(style.Grow(1))
		ui.Button(locales.Cancel()).Disabled(busy).OnClick(func() { host.Leave(nil) })
		ui.PrimaryButton(locales.MergeApply()).Disabled(func() bool {
			w.track()
			canApply := w.File != nil && w.Choice != "" && !w.showBase
			if w.File != nil && w.File.Text && w.remaining() > 0 && !w.manual {
				canApply = false
			}
			return !canApply || w.Busy
		}).OnClick(func() {
			if w.manual || w.Choice == "result" && strings.Contains(w.views[1].Buffer.String(), "<<<<<<<") {
				host.Confirm(locales.MergeManualConfirm(), host.Apply)
			} else {
				host.Apply()
			}
		})
	})
}
