// INPUT: git.MergeFile 的三方内容与宿主回调 Host。
// OUTPUT: Window 三方合并冲突解决器状态、冲突块追踪、结果序列化与三栏模态面板。
// POS: Resolve Conflicts 的独立 UI 包。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package mergeui

import (
	"bytes"
	"fmt"
	"strings"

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
}

// NewWindow creates a merge window ready to receive git.ReadMerge output.
func NewWindow(root, path string) *Window {
	return &Window{Root: root, Path: path, Choice: "result"}
}

// SetLoaded installs the loaded MergeFile into w and initializes its editors.
func (w *Window) SetLoaded(file *git.MergeFile, newEditor func(path, text string, readOnly bool) *editor.State) {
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
	w.active = i
	b := w.blocks[i]
	w.views[0].Select(b.sideStart[0], b.sideStart[0]+len(b.left))
	w.views[1].Select(b.start, b.end)
	w.views[2].Select(b.sideStart[1], b.sideStart[1]+len(b.right))
}

func (w *Window) replaceBlock(index int, text string) {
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

// View renders the three-way merge modal overlay.
func (w *Window) View(c *ui.Context, topOffset float32, edTheme *editor.Theme, hasConfirm bool, host Host) {
	ui.Overlay(c, func() {
		frame := ui.Column(c.Key(w)).Absolute().Left(8).Right(8).Top(topOffset).Bottom(8).Modal().Radius(7).Border(1, theme.Of(c).PopoverEdge).Background(theme.Of(c).Editor)
		frame.Children(func() {
			ui.Row(c).FillWidth().Height(34).Padding(0, 10).Gap(8).AlignItems(ui.Center).Background(theme.Of(c).Toolbar).Children(func() {
				ui.Text(c, locales.MergeTitle()).Bold()
				ui.Text(c, w.Path).SingleLine().Ellipsis("…").Grow(1)
				if len(w.blocks) > 0 && !w.manual {
					if widget.GlyphButton(c, glyph.Back, locales.MergePrev(), locales.MergePrev(), false, w.active == 0).Clicked() {
						w.goTo(w.active - 1)
					}
					ui.Text(c, fmt.Sprintf("%d / %d", w.active+1, len(w.blocks)))
					if widget.GlyphButton(c, glyph.Forward, locales.MergeNext(), locales.MergeNext(), false, w.active+1 >= len(w.blocks)).Clicked() {
						w.goTo(w.active + 1)
					}
				}
			})
			if w.Err != "" {
				ui.Text(c, w.Err).FillWidth().Wrap().TextColor(theme.Of(c).Err).Padding(6)
			}
			switch {
			case w.File == nil:
				ui.Column(c).Grow(1).Center().Children(func() {
					if w.Err == "" {
						ui.Spinner(c)
					}
				})
			case !w.File.Text:
				ui.Row(c).Grow(1).FillWidth().Center().Gap(12).Children(func() {
					for i, s := range []git.MergeStage{w.File.Left, w.File.Right} {
						key, label := "left", locales.MergeYours()
						if i == 1 {
							key, label = "right", locales.MergeTheirs()
						}
						if s.Blob == "" {
							label += " · " + locales.MergeDeleted()
						}
						if w.Choice == key {
							label = "✓ " + label
						}
						ui.Button(c, label).Disabled(w.Busy).OnClick(func() { w.Choice = key })
					}
				})
			default:
				w.renderPanes(c, edTheme, host)
			}
			w.renderFooter(c, host)
		})
		if frame.OverlayShortcut(0, ui.KeyEscape) && !w.Busy && !hasConfirm {
			host.Leave(nil)
		}
	})
}

func (w *Window) renderPanes(c *ui.Context, edTheme *editor.Theme, host Host) {
	w.syncEdits()
	views := w.views
	if w.showBase {
		views[1] = w.ancestor
	}
	var before [3]float64
	for i, st := range views {
		before[i] = st.ScrollY()
	}
	ui.Row(c).Grow(1).FillWidth().Children(func() {
		for i, label := range []string{locales.MergeYours(), locales.MergeResult(), locales.MergeTheirs()} {
			ui.Column(c.Key(i)).Grow(1).MinWidth(0).FillHeight().BorderWidth(0, 1, 0, 0).BorderColor(theme.Of(c).Hairline).Children(func() {
				ui.Row(c).FillWidth().Height(32).Padding(0, 6).Gap(4).AlignItems(ui.Center).Background(theme.Of(c).TabBar).Children(func() {
					if i == 1 && w.showBase {
						label = locales.MergeBase()
					}
					ui.Text(c, label).Bold().Grow(1)
					if i == 1 && w.File.Base.Blob != "" {
						toggle := locales.MergeBase()
						if w.showBase {
							toggle = locales.MergeResult()
						}
						ui.Button(c, toggle).OnClick(func() {
							if w.ancestor == nil {
								w.ancestor = host.NewEditor(w.Path, w.File.Base.Text, true)
							}
							w.showBase = !w.showBase
						})
					}
				})
				ui.Row(c).Grow(1).FillWidth().Children(func() {
					if !w.manual && !w.showBase && i != 0 {
						w.renderGutter(c, views[i], i)
					}
					views[i].ReadOnly = i != 1 || w.showBase || w.Busy
					ed := editor.View(c.Key(views[i]), views[i]).Grow(1).MinWidth(0).FillHeight()
					if !w.manual && !(w.showBase && i == 1) {
						w.drawHighlights(ed, views[i], i, edTheme)
					}
					if !w.manual && !w.showBase && i == 0 {
						w.renderGutter(c, views[i], i)
					}
				})
			})
		}
	})
	for i, st := range views {
		if delta := st.ScrollY() - before[i]; delta != 0 {
			for j, other := range views {
				if j != i {
					other.SetScrollY(before[j] + delta)
				}
			}
			break
		}
	}
}

func (w *Window) drawHighlights(ed ui.Element, st *editor.State, col int, edTheme *editor.Theme) {
	ed.DrawOver(func(p *ui.Painter, r ui.Rect) {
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
				tint := edTheme.Deleted
				if b.resolved() || col == 0 && b.done[0] || col == 2 && b.done[1] {
					tint = edTheme.Added
				}
				p.Fill(ui.Rect{X: r.X, Y: y, W: r.W, H: h}, tint.Alpha(.13), 0)
				p.Fill(ui.Rect{X: r.X, Y: y, W: 2, H: h}, tint.Alpha(.85), 0)
			}
		})
	})
}

func (w *Window) renderFooter(c *ui.Context, host Host) {
	ui.Row(c).FillWidth().MinHeight(38).Padding(5, 8).Gap(6).AlignItems(ui.Center).Wrap().Background(theme.Of(c).Toolbar).Children(func() {
		canApply := w.File != nil && w.Choice != "" && !w.showBase
		if w.File != nil && w.File.Text {
			remaining := 0
			for _, b := range w.blocks {
				if !b.resolved() {
					remaining++
				}
			}
			if !w.manual && len(w.blocks) > 0 {
				ui.Text(c, fmt.Sprintf(locales.MergeRemaining(), remaining)).TextColor(theme.Of(c).Muted)
			}
			ui.Button(c, locales.MergeFileActions()).Disabled(w.Busy).Menu(func(menu *ui.Menu) {
				if menu.Item(locales.MergeRestart()).Chosen() {
					host.Confirm(locales.MergeRestart(), func() { w.InitText(host.NewEditor) })
				}
				if menu.Item(locales.MergeWorking()).Chosen() {
					host.Confirm(locales.MergeWorking(), func() {
						w.manual = true
						w.views[1].Buffer.Set(strings.ReplaceAll(w.File.Working, "\r\n", "\n"))
					})
				}
				for i, label := range []string{locales.MergeWholeLeft(), locales.MergeWholeRight()} {
					if menu.Item(label).Chosen() {
						host.Confirm(label, func() {
							if i == 0 {
								w.Choice = "left"
							} else {
								w.Choice = "right"
							}
							host.Apply()
						})
					}
				}
			})
			if remaining > 0 && !w.manual {
				canApply = false
			}
		}
		ui.Box(c).Grow(1)
		ui.Button(c, locales.Cancel()).Disabled(w.Busy).OnClick(func() { host.Leave(nil) })
		ui.PrimaryButton(c, locales.MergeApply()).Disabled(!canApply || w.Busy).OnClick(func() {
			if w.manual || w.Choice == "result" && strings.Contains(w.views[1].Buffer.String(), "<<<<<<<") {
				host.Confirm(locales.MergeManualConfirm(), host.Apply)
			} else {
				host.Apply()
			}
		})
	})
}
