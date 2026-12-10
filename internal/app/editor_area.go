// INPUT: 编辑器组布局、标签拖拽与 git 改动条。
// OUTPUT: 编辑区布局（Markdown 并排时联动两侧滚动）、分屏放置区、组内取焦点 groupFocusTo、源码视图与其跟随滚动的位置信号 followEditor、行号栏右侧分隔线、改动条与其 IntelliJ 式弹窗（工具条 + 原有行）、相关项弹窗与右上角的检查小部件（错误 / 警告计数）。
// POS: 编辑区的绘制主体；标签栏在 tabbar.go。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/git"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

// tabDrag is a tab, or a file of the tree, being dragged: onto a tab bar
// it goes among the tabs, onto an editor's edge it splits the editor.
type tabDrag struct {
	from   *group // nil for a file of the tree
	path   string
	change *git.Change
	staged bool
}

func (a *App) editorArea() {
	a.sync(func() {
		if target := a.focusGroupTarget; target != nil && (a.layout.find(target) == nil || target.focusHandle.FocusWithin()) {
			a.focusGroupTarget = nil
		}
	})
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Background(theme.Of().Editor)).Children(func() {
		on(a, func() string { return layoutShape(a.layout) }, func(string) { a.layoutView(a.layout) })
	})
}

// layoutShape names the groups of n and how they split: the editor area
// is made again when it changes.
func layoutShape(n *layout) string {
	switch {
	case n == nil:
		return ""
	case n.g != nil:
		return fmt.Sprintf("%p", n.g)
	}
	return fmt.Sprintf("%p(%v %s %s)", n, n.vertical, layoutShape(n.a), layoutShape(n.b))
}

func (a *App) layoutView(n *layout) {
	if n == nil {
		return
	}
	if n.g != nil {
		a.groupView(n.g)
		return
	}
	left, right := n.a, n.b
	first, second := func() { a.layoutView(left) }, func() { a.layoutView(right) }
	pct := bind(a, &n.pct, a.saveConfigSoon)
	if n.vertical {
		widget.SplitPanes(ui.SplitVerticalPercent, pct, first, second).Style(style.Grow(1), style.Width(style.Fill))
	} else {
		widget.SplitPanes(ui.SplitPercent, pct, first, second).Style(style.Grow(1), style.Height(style.Fill))
	}
}

func (a *App) groupView(g *group) {
	col := ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Height(style.Fill)).FocusRing(false).Ref(&g.focusHandle).Label(fmt.Sprintf("%s %d", locales.Catalog.Format(i18n.Locale(), "editorGroup", nil), g.id))
	col.Focusable()
	// A group with nothing to focus in it takes the focus itself.
	focusSelf := func() {
		if a.focusGroupTarget == g && !a.groupHasFocusTarget(g) && !g.focusHandle.FocusWithin() {
			g.focusHandle.Focus()
		}
	}
	a.sync(focusSelf)
	if a.focusGroupTarget == g && !a.groupHasFocusTarget(g) {
		col.AutoFocus()
	}
	col.Children(func() {
		pal := theme.Of()
		a.when(func() bool { return len(g.order) > 0 }, func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(editorTabBarHeight), style.Padding(0, 6, 0, 0), style.Align(style.Center), style.Background(pal.Editor), style.BorderColor(pal.Separator), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				on(a, func() bool { return len(g.order) == 1 }, func(one bool) {
					if one {
						a.tabBar(g)
					} else {
						a.scrollingTabBar(g)
					}
				})
				ui.Row().Style(style.NoShrink(true), style.Align(style.Center)).Children(func() { a.tabActions(g) })
			})
		})
		a.dropArea(g, func() { a.groupContent(g) })
	})
}

func (a *App) scrollingTabBar(g *group) {
	c := ui.Current()
	state := ui.NewScrollState()
	scroll := ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Grow(1), style.Basis(0), style.MinWidth(0), style.Height(editorTabBarHeight)).TrackScroll(state)
	// The native track shows while the tabs scroll, and collapses, with
	// where it takes the pointer, once they rest.
	hide := func() { scroll.ScrollbarInsets(style.Edges{Right: 1e5}) }
	hide()
	cancel := func() {}
	ui.Watch(state.X, func(_, _ float32) {
		cancel()
		scroll.ScrollbarInsets(style.Edges{})
		cancel = c.After(350*time.Millisecond, hide)
	})
	ui.OnCleanup(func() { cancel() })
	scroll.Children(func() { a.tabBar(g) })
}

// dropArea takes tabs and files dropped onto an editor: on its edges they
// open in a new editor there, in its middle in this one.
func (a *App) dropArea(g *group, content func()) {
	area := ui.Column().Style(style.Grow(1), style.Width(style.Fill))
	over, zone := ui.NewSignal(false), ui.NewSignal(sideNone)
	zoneOf := func(at ui.Point) side {
		x, y, _ := area.WindowToLocal(at.X, at.Y)
		b := area.LayoutBounds()
		return zoneAt(x, y, b.W, b.H)
	}
	area.OnDragOver(func(_ *tabDrag, in bool) { over.Set(in) })
	area.OnDragMove(func(_ *tabDrag, at ui.Point) { zone.Set(zoneOf(at)) })
	area.OnDrop(func(v *tabDrag, at ui.Point) {
		defer a.touch()
		over.Set(false)
		a.dropTab(v, g, zoneOf(at), len(g.order))
	})
	area.OnFileDragOver(over.Set)
	area.OnFileDragMove(func(at ui.Point) { zone.Set(zoneOf(at)) })
	area.OnFileDrop(func(paths []string) {
		defer a.touch()
		over.Set(false)
		a.openDropped(g, zone.Peek(), paths)
	})
	area.Children(func() {
		content()
		ui.Show(over.Get, func() {
			size := area.Size()
			half := func(h bool) func() float32 {
				return func() float32 {
					if h {
						return size.Get().Height/2 - 8
					}
					return size.Get().Width/2 - 8
				}
			}
			ui.DynamicOn(zone.Get, func(z side) {
				pal := theme.Of()
				hl := ui.Box().Style(style.Position(style.Absolute), style.Background(pal.DropZone), style.Radius(6), style.BorderWidth(1), style.BorderColor(pal.Separator)).PassThrough(true)
				switch z {
				case sideLeft:
					hl.Style(style.Left(4), style.Top(4), style.Bottom(4), style.Width(half(false)))
				case sideRight:
					hl.Style(style.Right(4), style.Top(4), style.Bottom(4), style.Width(half(false)))
				case sideTop:
					hl.Style(style.Left(4), style.Right(4), style.Top(4), style.Height(half(true)))
				case sideBottom:
					hl.Style(style.Left(4), style.Right(4), style.Bottom(4), style.Height(half(true)))
				default:
					hl.Style(style.Left(4), style.Right(4), style.Top(4), style.Bottom(4))
				}
			})
		})
	})
}

// zoneAt says where over an editor of w×h a drop at x, y goes: within a
// quarter of an edge, beside it; elsewhere into the editor.
func zoneAt(x, y, w, h float32) side {
	if w <= 0 || h <= 0 {
		return sideNone
	}
	fx, fy := x/w, y/h
	edge := min(fx, 1-fx, fy, 1-fy)
	if edge > 0.25 {
		return sideNone
	}
	switch edge {
	case fx:
		return sideLeft
	case 1 - fx:
		return sideRight
	case fy:
		return sideTop
	}
	return sideBottom
}

func (a *App) dropTab(v *tabDrag, g *group, s side, at int) {
	a.cancelNav()
	if v.change != nil {
		a.showGitDiffIn(*v.change, v.staged, g, s, at, false)
		return
	}
	if v.from == nil || !v.from.has(v.path) {
		if a.isTreeDir(v.path) {
			return
		}
		// A file from the tree.
		target := g
		if s != sideNone {
			target = a.splitBeside(g, s)
		}
		a.openIn(target, v.path, goTo{})
		return
	}
	a.moveTab(v.from, v.path, g, s, at)
}

// contentKey is what a group shows: its content is made again when it
// changes.
type contentKey struct {
	diff        *gitDiffTab
	state       *editor.DiffState
	commit, log bool
	doc         *doc
}

func (a *App) groupContent(g *group) {
	on(a, func() contentKey {
		if v := g.diffs[g.active]; v != nil {
			return contentKey{diff: v, state: v.state, commit: v.commit != nil, log: v.log != nil}
		}
		return contentKey{doc: a.docs[g.active]}
	}, func(k contentKey) {
		v := k.diff
		switch {
		case v != nil && k.commit:
			a.commitContent(g, v.commit)
		case v != nil && k.log:
			ui.Column().Style(style.Grow(1), style.Width(style.Fill)).Children(func() { a.gitLogBody(v.log) })
		case v != nil && k.state == nil:
			ui.Row().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
				ui.Spinner()
				ui.Text(locales.MsgReading() + v.name + "…").Style(style.TextColor(theme.Of().Muted))
			})
		case v != nil:
			view := a.workingDiffView(v)
			a.groupFocusTo(g, func() { view.Focus() })
			a.followFocus(g, view)
		case k.doc == nil:
			ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(6)).Children(func() {
				ui.Text(locales.MsgNoEditor()).Style(style.FontSize(widget.FontSize(20)), style.TextColor(theme.Of().Dim))
				ui.Text(locales.MsgChooseAFileInTheNavigatorOrPress()+widget.KeyLabel("Cmd+Shift+", "O")+locales.MsgToOpenOneQuickly()).Style(style.FontSize(widget.FontSize(12)), style.TextColor(theme.Of().Dim))
			})
		default:
			a.document(g, k.doc)
		}
	})
}

// groupFocusTo gives the keyboard to what focus focuses while a
// navigation takes it to g.
func (a *App) groupFocusTo(g *group, focus func()) {
	a.sync(func() {
		if a.focusGroupTarget == g && !g.focusHandle.FocusWithin() {
			focus()
		}
	})
}

// followFocus makes g the focused group as the focus comes into view,
// an editor of it, unless a navigation is taking it to another group.
func (a *App) followFocus(g *group, view ui.Element) {
	ui.Watch(view.FocusWithin, func(in, _ bool) {
		if in && a.focusGroupTarget == nil && a.focus != g {
			defer a.touch()
			a.focus = g
		}
	})
}

// docKey is how a document shows: what shows of it is made again when it
// changes.
type docKey struct {
	state string
	err   string
	st    *editor.State
}

func (a *App) document(g *group, d *doc) {
	on(a, func() docKey {
		st := g.eds[d.path]
		switch {
		case d.err != nil:
			return docKey{state: "error", err: describeErr(d.err)}
		case d.loading && st == nil:
			return docKey{state: "loading"}
		case g.hexPreview[d.path] || d.kind == workspace.Binary && d.image == nil:
			return docKey{state: "hex"}
		case d.image != nil:
			return docKey{state: "image"}
		case d.kind == workspace.TooLarge:
			return docKey{state: "large"}
		case d.kind == workspace.BadEncoding:
			return docKey{state: "encoding"}
		case st != nil:
			return docKey{state: "editor", st: st}
		}
		return docKey{}
	}, func(k docKey) {
		switch k.state {
		case "error":
			a.message(locales.MsgCouldNotOpen()+d.name, k.err, locales.Retry(), func() { a.reloadDoc(d) })
		case "loading":
			ui.Row().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8)).Children(func() {
				ui.Spinner()
				ui.Text(locales.MsgLoading2() + d.name + "…").Style(style.TextColor(theme.Of().Muted))
			})
		case "hex":
			a.hexView(g, d)
		case "image":
			a.imagePreview(g, d)
		case "large":
			a.message(locales.TooLargeTitle(d.name),
				locales.TooLargeDetail(widget.ByteSize(d.size), widget.ByteSize(workspace.MaxSize)), "", nil)
		case "encoding":
			a.message(locales.BadEncodingTitle(d.name),
				locales.BadEncodingDetail(), locales.ShowReplacement(), func() {
					d.lossy = true
					a.reloadDoc(d)
				})
		case "editor":
			a.textDocument(g, d, k.st)
		}
	})
}

// textDocument is a document in its editor st: the banners over it, then
// its source, its preview, or both.
func (a *App) textDocument(g *group, d *doc, st *editor.State) {
	pal := theme.Of()
	// The text changed: the language server, the drafts and the place of
	// the last edit follow it.
	ui.Watch(st.Version, func(v, prev uint64) {
		if v == d.lspVersion {
			return
		}
		if prev != 0 {
			defer a.touch()
		}
		a.invalidateHover()
		d.lspVersion = v
		if d.untitled {
			a.cacheDraft(d)
		} else if !d.lossy {
			a.cacheRecovery(d)
		}
		if m := a.serverFor(d.path); m != nil {
			m.Changed(d.uri, d.buf.Snapshot())
		}
		if d.buf.Modified() && g.preview == d.path {
			g.preview = ""
		}
		if p := a.git.peek; p != nil && p.doc == d && p.version != v {
			a.git.peek = nil
		}
	})
	on(a, func() string {
		repo, status := a.treeGitStatus(d.path)
		if status != '!' {
			return ""
		}
		rel, err := filepath.Rel(repo, workspace.DocPath(a.realRoot, a.root, d.path))
		if err != nil {
			return ""
		}
		return repo + "\x00" + filepath.ToSlash(rel)
	}, func(k string) {
		if repo, rel, ok := strings.Cut(k, "\x00"); ok {
			a.banner(pal.WarnBg, locales.MergeSection(), []action{{locales.MergeTitle(), func() { a.openMergeAt(repo, rel) }}})
		}
	})
	a.when(func() bool { return d.conflict }, func() {
		a.banner(pal.WarnBg, locales.FileChangedBanner(), []action{{locales.Overwrite(), func() { a.saveDoc(d, true) }}})
	})
	a.when(func() bool { return d.gone }, func() {
		a.banner(pal.WarnBg, locales.FileDeletedBanner(), []action{
			{locales.Reload(), func() { a.reloadDoc(d) }},
			{locales.Close(), func() { a.closeTab(g, g.active) }},
		})
	})
	a.when(func() bool { return d.plain || d.lossy }, func() {
		msg := a.text(func() string {
			if d.lossy {
				return "Bytes that are not UTF-8 show as �. This file is read-only to protect its encoding."
			}
			return "Large file: syntax highlighting is off."
		})
		ui.Text(msg).Style(style.FontSize(widget.FontSize(11)), style.TextColor(pal.Muted), style.Padding(3, 12), style.Width(style.Fill), style.Background(pal.TabBar))
	})
	on(a, func() markdownMode { return g.markdownModes[d.path] }, func(mode markdownMode) {
		switch mode {
		case markdownRendered:
			a.markdownView(g, d)
		case markdownSideBySide:
			widget.SplitPanesLine(pal.Separator, ui.SplitPercent, bind(a, &g.markdownSplitPercent, nil), func() { a.sourceView(g, d, st) }, func() { a.markdownView(g, d) }).Style(style.Grow(1), style.Width(style.Fill))
			if isMarkdown(d.path) {
				a.syncMarkdownScroll(d, st)
			}
		default:
			a.sourceView(g, d, st)
		}
	})
}

// editorView is where an editor shows, as the last frame laid it out:
// the elements over it follow it.
type editorView struct {
	bounds  ui.Rect // in the window
	scrollY float64
	textX   float32 // where the text starts, right of the gutter
	caret   ui.Rect // in the editor
	version uint64
}

// lineY is where line's top shows in the window.
func (v editorView) lineY(st *editor.State, line int) float32 {
	return v.bounds.Y + float32(st.LineTop(line)-v.scrollY)
}

// gutterEnd is where the editor's gutter ends, in the window: its
// numbers, change bars and fold markers, left of the text's padding.
func (v editorView) gutterEnd() float32 { return v.bounds.X + v.textX - 4 }

// followEditor keeps the view of ed, the editor of st, through the frames
// after something moved it: an input, a change of the app's, of its text
// or of its size. kick follows it again.
func (a *App) followEditor(st *editor.State, ed ui.Element) (view *ui.Signal[editorView], kick func()) {
	view = ui.NewSignal(editorView{})
	read := func() editorView {
		v := editorView{bounds: ed.Bounds(), scrollY: st.ScrollY(), textX: st.TextX(), version: st.Buffer.Version()}
		v.caret, _ = st.Rect(st.Cursor())
		return v
	}
	idle := 0
	loop := ui.OnFrame(func(ui.Frame) bool {
		if v := ui.Untrack(read); v != view.Peek() {
			view.Set(v)
			idle = 0
		} else {
			idle++
		}
		return idle < 4
	})
	kick = func() {
		idle = 0
		loop.Start()
	}
	a.sync(kick)
	size := ed.Size()
	ui.Watch(size.Get, func(_, _ ui.Size) { kick() })
	ui.Watch(st.Version, func(_, _ uint64) { kick() })
	return view, kick
}

func (a *App) sourceView(g *group, d *doc, st *editor.State) {
	var (
		ed   ui.Element
		view *ui.Signal[editorView]
		kick func()
	)
	pointer := ui.NewSignal(ui.Point{X: -1, Y: -1})
	// The editor reads its options as it is made.
	st.OnInput = func(ev editor.InputEvent) bool {
		if kick == nil {
			return false
		}
		kick()
		b := view.Peek().bounds
		switch ev.Kind {
		case editor.InputPointerMove, editor.InputPointerDown:
			pointer.Set(ui.Point{X: b.X + ev.X, Y: b.Y + ev.Y})
		}
		if a.changeBarInput(g, d, st, ui.Point{X: b.X, Y: b.Y}, ev) {
			return true
		}
		return a.markdownInput(d, st, ev)
	}
	st.GutterMarks = a.bookmarkMarks(d.path)
	moved := ui.NewSignal(0)
	ui.Row().Style(style.Align(style.Stretch), style.Grow(1), style.Width(style.Fill), style.MinHeight(0)).Children(func() {
		a.when(func() bool { return d.blameOpen }, func() { a.blameStrip(d, st, moved) })
		// What shows over the editor is in it, where it is: a dialog
		// opened over the window stays above it.
		ui.Box().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0)).Children(func() {
			ed = editor.View(st).Style(style.Width(style.Fill), style.Height(style.Fill))
			view, kick = a.followEditor(st, ed)
			a.changeBars(g, d, st, view, pointer)
			a.inspectionWidget(g, d, view)
		})
	})
	ed.OnHover(func(in bool) {
		if !in {
			pointer.Set(ui.Point{X: -1, Y: -1})
		}
	})
	ui.Watch(view.Get, func(v, _ editorView) {
		moved.Update(func(n int) int { return n + 1 })
		b := v.bounds
		g.caretAnchor = ui.Point{X: min(b.X+b.W-4, b.X+v.caret.X), Y: min(b.Y+b.H-4, max(b.Y, b.Y+v.caret.Y+v.caret.H))}
	})
	a.sync(func() {
		if marks := a.bookmarkMarks(d.path); !slices.Equal(marks, st.GutterMarks) {
			st.GutterMarks = marks
			st.Refresh()
		}
	})
	a.gutterSeparator(st, ed, view)
	on(a, func() *gitPeek {
		if p := a.git.peek; p != nil && p.doc == d && p.group == g && p.version == d.buf.Version() {
			return p
		}
		return nil
	}, func(p *gitPeek) {
		if p != nil {
			a.gitChangePopup(view, st, p)
		}
	})
	on(a, func() *defChoices {
		if ch := a.choices; ch != nil && ch.g == g && ch.from.Path == d.path {
			return ch
		}
		return nil
	}, func(ch *defChoices) {
		if ch == nil {
			return
		}
		closeLabel := "Close References Preview"
		if ch.title == "definitions" {
			closeLabel = "Close Definitions Preview"
		}
		title := a.text(func() string { return fmt.Sprintf("%d %s", len(ch.locs), ch.title) })
		a.editorPeek(view, st, ch.from.Line, title, closeLabel, 264, func() { a.choices = nil }, nil, func() { a.relatedView(ch) })
	})
	// Focus: a navigation that came here gives the keys to the editor,
	// which the focused group's has as it shows.
	if a.focusEditor == st || a.focusGroupTarget == g || g == a.focus && !a.term.open && !a.term.log {
		ed.AutoFocus()
		if a.focusEditor == st {
			a.focusEditor = nil
		}
	}
	a.sync(func() {
		if a.focusEditor == st {
			a.focusEditor = nil
			ed.Focus()
		} else if a.focusGroupTarget == g && !ed.FocusWithin() {
			ed.Focus()
		}
	})
	a.followFocus(g, ed)
	ui.Watch(st.Version, func(_, _ uint64) { a.noteEdit(d, st, ui.Untrack(ed.FocusWithin)) })
}

// changeBars are the faces of the editor's Git change bars, over them in
// the box around the editor; g.changeBars has them in the window. The
// pointer passes through to the editor, which keeps the wheel and takes
// the press (changeBarInput).
func (a *App) changeBars(g *group, d *doc, st *editor.State, view *ui.Signal[editorView], pointer *ui.Signal[ui.Point]) {
	ui.DynamicOn(func() string {
		a.track()
		v := view.Get()
		g.changeBars = g.changeBars[:0]
		if d.gitChanges == nil || v.bounds.H <= 0 {
			return ""
		}
		lh := st.Font.Size
		if lh <= 0 {
			lh = 13
		}
		if st.LineHeight > 0 {
			lh *= st.LineHeight
		} else {
			lh *= 1.5
		}
		// The editor paints its change bars immediately before the fold
		// gutter.
		barX := v.gutterEnd() - 7
		if !st.NoFolding {
			barX -= lh * 0.8
		}
		first, last := st.VisibleLines()
		lines := d.buf.LineCount()
		for _, h := range d.gitChanges.Hunks() {
			line := min(h.NewStart, lines-1)
			end := max(h.NewEnd, line+1)
			if end <= first || line > last {
				continue
			}
			top := max(v.bounds.Y, v.lineY(st, line))
			bottom := min(v.bounds.Y+v.bounds.H, v.lineY(st, min(end, lines)))
			if bottom <= top {
				continue
			}
			g.changeBars = append(g.changeBars, changeBar{r: ui.Rect{X: barX - 3, Y: top, W: 9, H: bottom - top}, line: line})
		}
		return fmt.Sprint(g.changeBars)
	}, func(string) {
		bars := slices.Clone(g.changeBars)
		at := view.Peek().bounds
		for _, bar := range bars {
			b := ui.ButtonBase().Style(style.Position(style.Absolute), style.Left(bar.r.X-at.X), style.Top(bar.r.Y-at.Y), style.Width(bar.r.W), style.Height(bar.r.H), style.Radius(3),
				style.When(func() bool { return bar.r.Contains(pointer.Get()) }, style.Background(theme.HoverWash))).
				PassThrough(true).Label(fmt.Sprintf(locales.MsgShowGitChangeAtLineD(), bar.line+1))
			b.OnClick(a.do(func() { a.showGitPeek(g, d, st, bar.line) }))
		}
	})
}

// inspectionWidget is IntelliJ's at the editor's top right: how many
// errors and warnings the language server found in the file, or a check
// when it found none, with arrows to the previous and next problem.
func (a *App) inspectionWidget(g *group, d *doc, view *ui.Signal[editorView]) {
	type counts struct{ shown, errors, warnings int }
	on(a, func() counts {
		if !d.diagnosed || d.diagnosticVersion != d.buf.Version() || view.Get().bounds.W < 240 {
			return counts{}
		}
		c := counts{shown: 1}
		for _, p := range d.diagnostics {
			switch p.Severity {
			case editor.SeverityError:
				c.errors++
			case editor.SeverityWarning:
				c.warnings++
			}
		}
		return c
	}, func(n counts) {
		if n.shown == 0 {
			return
		}
		pal := theme.Of()
		ui.Row().Style(style.Position(style.Absolute), style.Top(4), style.Right(18), style.Height(20), style.Padding(0, 4), style.Gap(6), style.Align(style.Center), style.Radius(4), style.Background(pal.Editor)).Children(func() {
			if n.errors+n.warnings == 0 {
				glyph.Draw(glyph.Check, 13, pal.Ok).Tooltip(locales.InspectionNoProblems())
				return
			}
			count := func(icon *ui.SVG, n int, tint style.Color, tip string) {
				if n == 0 {
					return
				}
				ui.Row().Style(style.Gap(3), style.Align(style.Center)).Tooltip(tip).Children(func() {
					glyph.Draw(icon, 13, tint)
					ui.Text(fmt.Sprint(n)).Style(style.FontSize(widget.FontSize(12)), style.TextColor(pal.Muted))
				})
			}
			count(glyph.ErrorMark, n.errors, pal.Err, fmt.Sprintf(locales.InspectionErrors(), n.errors))
			count(glyph.WarningMark, n.warnings, pal.Warn, fmt.Sprintf(locales.InspectionWarnings(), n.warnings))
			for _, step := range []int{-1, 1} {
				icon, label := glyph.ChangeUp, commandLabel("Previous Problem")
				if step > 0 {
					icon, label = glyph.ChangeDown, commandLabel("Next Problem")
				}
				widget.GlyphButton(icon, label, label, false, false).OnClick(a.do(func() {
					a.focus = g
					a.goToProblem(step)
				}))
			}
		})
	})
}

// gitChangePopup is IntelliJ's popup of a change marker: under the
// changed lines, a toolbar tab over the lines the change replaced, laid
// where the editor's text is so that they line up with the text, across
// to the editor's right edge. A press elsewhere or Escape closes it.
func (a *App) gitChangePopup(view *ui.Signal[editorView], st *editor.State, p *gitPeek) {
	hunks := p.diff.Hunks()
	if p.index >= len(hunks) {
		return
	}
	h := hunks[p.index]
	fontSize, lineHeight := st.Font.Size, st.LineHeight
	if fontSize <= 0 {
		fontSize = 13
	}
	if lineHeight <= 0 {
		lineHeight = 1.5
	}
	const toolbar = 28
	lines := st.Buffer.LineCount()
	first := min(h.NewStart, lines-1)
	last := min(max(h.NewEnd, first+1), lines)
	pal := theme.Of()
	bg := a.edTheme.ActiveLine
	on(a, func() bool { return p.detailed }, func(detailed bool) {
		content := func() float32 {
			c := float32(0)
			if detailed {
				c = diffHeight(st, p.diff)
			} else if p.original != nil {
				c = float32(p.original.Buffer.LineCount())*fontSize*lineHeight + 4
			}
			return min(c, max(3*fontSize*lineHeight, view.Get().bounds.H/2))
		}
		height := func() float32 {
			if c := content(); c > 0 {
				return toolbar + c + 1 // the fragment's bottom border
			}
			return toolbar
		}
		y := func() float32 {
			v := view.Get()
			b, h := v.bounds, height()
			top, y := v.lineY(st, first), v.lineY(st, last)
			if y+h > b.Y+b.H && top-h >= b.Y {
				y = top - h
			}
			return min(max(y, b.Y), max(b.Y, b.Y+b.H-h))
		}
		// The fragment's editor has neither numbers nor folds: its text
		// starts 14 in, where the source's starts right of its gutter.
		x := func() float32 { v := view.Get(); return max(v.bounds.X, v.bounds.X+v.textX-14) }
		width := func() float32 { b := view.Get().bounds; return max(240, b.X+b.W-x()-12) }
		ui.Overlay(func() {
			box := ui.Column().Style(style.Position(style.Absolute), style.Left(x), style.Top(y), style.Width(width)).Label(locales.MsgGitChangePreview())
			box.OnPressOutside(a.do(func() {
				if a.git.peek == p {
					a.git.peek = nil
				}
			}))
			box.Children(func() {
				ui.Row().Style(style.AlignSelf(style.Start), style.Height(toolbar), style.Padding(1, 5), style.Gap(2), style.Align(style.Center), style.Background(bg), style.BorderColor(pal.PopoverEdge), style.BorderWidth(1, 1, 0, 1)).Children(func() { a.gitChangeTools(st, p, hunks) })
				if !detailed && p.original == nil {
					ui.Box().Style(style.Height(1), style.Width(style.Fill), style.Background(pal.PopoverEdge))
					return
				}
				ui.Column().Style(style.Width(style.Fill), style.Height(func() float32 { return content() + 2 }), style.Background(bg), style.BorderWidth(1), style.BorderColor(pal.PopoverEdge), style.Overflow(style.Clip)).Children(func() {
					if detailed {
						sc := scrollOf(&p.scroll)
						ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).TrackScroll(sc).Label(locales.MsgGitChangePreview()).Children(func() { editor.DiffView(p.diff).Style(style.Width(style.Fill)) })
						sc.ScrollTo(0, p.scrollY)
					} else {
						editor.View(p.original).Style(style.Width(style.Fill), style.Height(style.Fill)).Label(locales.MsgGitChangePreview())
					}
				})
			})
		})
	})
}

// gitChangeTools are the actions of IntelliJ's change marker popup, in its
// order: Previous and Next Change, Rollback, Show Diff, Copy, and the
// detailed differences shown in place.
func (a *App) gitChangeTools(st *editor.State, p *gitPeek, hunks []editor.DiffHunk) {
	navigate := func(i int) {
		line := min(hunks[i].NewStart, st.Buffer.LineCount()-1)
		st.GoTo(editor.Pos{Line: line})
		a.showGitPeek(p.group, p.doc, st, line)
		if a.git.peek != nil {
			a.git.peek.detailed = p.detailed
		}
	}
	prev, next := locales.CommandPreviousChange(), locales.CommandNextChange()
	widget.GlyphButton(glyph.ChangeUp, prev, prev, false, p.index == 0).OnClick(a.do(func() { navigate(p.index - 1) }))
	widget.GlyphButton(glyph.ChangeDown, next, next, false, p.index+1 >= len(hunks)).OnClick(a.do(func() { navigate(p.index + 1) }))
	revert := fmt.Sprintf(locales.DiffRollbackBlock(), p.index+1)
	widget.GlyphButton(glyph.GitDiscard, revert, revert, false, st.ReadOnly).OnClick(a.do(func() {
		if a.git.peek == p && st.Buffer.Version() == p.version {
			p.diff.Revert(p.index)
			a.git.peek = nil
			a.focusEditor = st
		}
	}))
	change, ok := a.fileChange(p.doc.path)
	diff := locales.CommitShowDiff()
	widget.GlyphButton(glyph.ShowDiff, diff, diff, false, !ok).OnClick(a.do(func() {
		a.git.peek = nil
		a.showGitDiff(change, false)
	}))
	copyTip := locales.GutterCopyOriginal()
	widget.GlyphButton(glyph.Copy, copyTip, copyTip, false, p.original == nil).OnClick(a.do(func() {
		if p.original != nil {
			a.services.WriteClipboard(p.original.Buffer.String())
		}
	}))
	detail := locales.GutterShowDifferences()
	widget.GlyphButton(glyph.DiffInline, detail, detail, p.detailed, false).OnClick(a.do(func() { p.detailed = !p.detailed }))
}

// fileChange is the working tree's change of the file an editor shows at
// path, which a repository may read through a link (/var is /private/var).
func (a *App) fileChange(path string) (git.Change, bool) {
	for _, ch := range a.git.changes {
		if id := changeID(ch); ch.Status() != '!' && (id == path || workspace.DocPath(a.root, a.realRoot, id) == path) {
			return ch, true
		}
	}
	return git.Change{}, false
}

func diffHunkOffset(st *editor.State, d *editor.DiffState, index int) float32 {
	if index <= 0 {
		return 0
	}
	fontSize, lineHeight := st.Font.Size, st.LineHeight
	if fontSize <= 0 {
		fontSize = 13
	}
	if lineHeight <= 0 {
		lineHeight = 1.5
	}
	context := d.ContextLines
	if context <= 0 {
		context = 3
	}
	var height float32
	shown := 0
	for i, h := range d.Hunks() {
		from := max(shown, h.NewStart-context)
		if from > shown {
			height += 32
		}
		if i == index {
			return max(0, height-float32(context)*fontSize*lineHeight)
		}
		after := min(d.New.LineCount(), h.NewEnd+context)
		height += float32(h.NewStart-from+h.OldEnd-h.OldStart+h.NewEnd-h.NewStart+after-h.NewEnd) * fontSize * lineHeight
		shown = after
	}
	return height
}

// changeBar is a Git change bar of an editor, in the window, and the line
// its change starts at.
type changeBar struct {
	r    ui.Rect
	line int
}

// changeBarInput opens the change of a bar pressed in the editor of d,
// whose top left is origin in the window, taking the press and its
// release from the editor. The bars take nothing else: the wheel over
// them scrolls the editor as anywhere in it.
func (a *App) changeBarInput(g *group, d *doc, st *editor.State, origin ui.Point, ev editor.InputEvent) bool {
	switch ev.Kind {
	case editor.InputPointerDown:
		if ev.Button != 0 {
			return false
		}
		for _, bar := range g.changeBars {
			if bar.r.Contains(ui.Point{X: origin.X + ev.X, Y: origin.Y + ev.Y}) {
				defer a.touch()
				g.changeBarPress = true
				a.showGitPeek(g, d, st, bar.line)
				return true
			}
		}
	case editor.InputPointerMove, editor.InputPointerUp:
		if g.changeBarPress {
			g.changeBarPress = ev.Kind == editor.InputPointerMove
			return true
		}
	}
	return false
}

// diffHeight is the height of a diff view of d in the editor's font:
// each hunk's lines and the context around them, as far as the text
// goes, and a bar for each run of lines folded away.
func diffHeight(st *editor.State, d *editor.DiffState) float32 {
	fontSize, lineHeight := st.Font.Size, st.LineHeight
	if fontSize <= 0 {
		fontSize = 13
	}
	if lineHeight <= 0 {
		lineHeight = 1.5
	}
	context := max(d.ContextLines, 0)
	if d.ContextLines == 0 {
		context = 3
	}
	n := d.New.LineCount()
	rows, shown := 0, 0 // shown: the new text's lines up to here shown or folded
	for _, h := range d.Hunks() {
		from := max(shown, h.NewStart-context)
		if from > shown {
			rows++ // the bar of the lines folded before
		}
		after := min(n, h.NewEnd+context)
		rows += h.NewStart - from + h.OldEnd - h.OldStart + h.NewEnd - h.NewStart + after - h.NewEnd
		shown = after
	}
	if shown < n {
		rows++
	}
	return float32(rows)*fontSize*lineHeight + 12
}

func (a *App) relatedView(ch *defChoices) {
	if ch.collapsed == nil {
		ch.collapsed = make(map[string]bool)
	}
	pal := theme.Of()
	ui.Row().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Stretch)).Children(func() {
		ui.Column().Style(style.Grow(2), style.Height(style.Fill), style.Overflow(style.Clip)).Children(func() {
			on(a, func() any {
				if ch.previewEditor != nil {
					return ch.previewEditor
				}
				return ch.buffers != nil
			}, func(any) {
				if ch.previewEditor == nil {
					message := "Loading code preview…"
					if ch.buffers != nil {
						message = "Code preview unavailable"
					}
					ui.Text(message).Style(style.FontSize(widget.FontSize(12)), style.TextColor(pal.Muted), style.Padding(12))
					return
				}
				editor.View(ch.previewEditor).Style(style.Grow(1), style.Width(style.Fill))
			})
		})
		ui.Column().Style(style.Grow(1), style.Height(style.Fill), style.BorderColor(pal.Separator), style.BorderWidth(0, 0, 0, 1)).Children(func() {
			ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Label(locales.MsgNavigationResults()).Children(func() {
				ui.Column().Style(style.Width(style.Fill)).Children(func() {
					a.live(func() { a.relatedRows(ch) })
				})
			})
		})
	})
}

// relatedRows are the files of the locations ch offers, each with its
// locations unless it is folded.
func (a *App) relatedRows(ch *defChoices) {
	pal := theme.Of()
	paths := make([]string, 0)
	groups := make(map[string][]int)
	for i, t := range ch.locs {
		if _, ok := groups[t.path]; !ok {
			paths = append(paths, t.path)
		}
		groups[t.path] = append(groups[t.path], i)
	}
	for _, path := range paths {
		indices := groups[path]
		file := ui.ButtonBase().Style(style.Width(style.Fill), style.Padding(5, 8), style.Gap(6), style.Hover(style.Background(pal.Pill))).Label(locales.MsgToggle() + ch.title + locales.MsgIn() + workspace.RelPath(a.root, path)).Tooltip(path)
		file.Children(func() {
			arrow := "▾"
			if ch.collapsed[path] {
				arrow = "▸"
			}
			ui.Text(arrow).Style(style.TextColor(pal.Muted))
			ui.Text(filepath.Base(path)).Style(style.FontSize(widget.FontSize(12)), style.SingleLine(true), style.Shrink(1))
			ui.Text(workspace.RelPath(a.root, filepath.Dir(path))).Style(style.FontSize(widget.FontSize(11)), style.TextColor(pal.Muted), style.SingleLine(true), style.Grow(1), style.Shrink(1))
			ui.Text(fmt.Sprint(len(indices))).Style(style.FontSize(widget.FontSize(11)), style.TextColor(pal.Muted))
		})
		file.OnClick(a.do(func() { ch.collapsed[path] = !ch.collapsed[path] }))
		if ch.collapsed[path] {
			continue
		}
		for _, i := range indices {
			t := ch.locs[i]
			label := fmt.Sprintf("%s:%d", workspace.RelPath(a.root, t.path), t.pos.Line+1)
			text := t.name
			if n := t.pos.Line - t.previewStart; n >= 0 && n < len(t.preview) {
				text = strings.TrimSpace(t.preview[n])
			}
			if text == "" {
				text = label
			}
			row := ui.ButtonBase().Style(style.Width(style.Fill), style.Padding(4, 8, 4, 25), style.Radius(4), style.Justify(style.Start)).Label(label).Tooltip(locales.MsgSelectToPreviewDoubleClickToOpen())
			if i == ch.selected {
				row.Style(style.Background(pal.SelectedRow))
			} else {
				row.Style(style.Hover(style.Background(pal.Pill)))
			}
			row.Children(func() {
				ui.Text(text).Style(style.FontSize(widget.FontSize(12)), style.SingleLine(true), style.Shrink(1))
			})
			row.OnPointer(func(ev ui.PointerEvent) {
				if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && a.choices == ch {
					defer a.touch()
					a.jump(ch.g, ch.from, t, ch.enc)
				}
			})
			row.OnClick(a.do(func() {
				if a.choices == ch {
					a.selectRelated(ch, i)
				}
			}))
		}
	}
}

// editorPeek shows content in a popover at a line of the editor, as
// Xcode's change and reference previews: rounded, lifted off the code by a
// soft shadow, below the line, or above it where there is no room below.
// A title "name — detail" shows the detail muted. It is as tall as
// contentHeight, the height content would take, up to a third of a
// screenful; content scrolls past that.
func (a *App) editorPeek(view *ui.Signal[editorView], st *editor.State, line int, title func() string, closeLabel string, contentHeight float32, close, tools, content func()) {
	c := ui.Current()
	const inset, gap = 12, 4
	fontSize := st.Font.Size
	if fontSize <= 0 {
		fontSize = 13
	}
	lineHeight := st.LineHeight
	if lineHeight <= 0 {
		lineHeight = 1.5
	}
	const header = 36
	height := func() float32 { return min(header+contentHeight, 300, max(120, view.Get().bounds.H-2*inset)) }
	y := func() float32 {
		v := view.Get()
		b, h := v.bounds, height()
		top := v.lineY(st, line)
		y := top + fontSize*lineHeight + gap
		if y+h > b.Y+b.H-inset && top-gap-h >= b.Y+inset {
			y = top - gap - h
		}
		return min(max(y, b.Y+inset), max(b.Y+inset, b.Y+b.H-inset-h))
	}
	pal := theme.Of()
	near, far := theme.Shade(0.08), theme.Shade(0.16)
	if ui.Untrack(c.Theme).Dark {
		near, far = theme.Shade(0.30), theme.Shade(0.45)
	}
	part := func(i int) func() string {
		return func() string {
			name, detail, _ := strings.Cut(title(), " — ")
			return []string{name, detail}[i]
		}
	}
	ui.Overlay(func() {
		ui.Column().Style(style.Position(style.Absolute), style.Left(func() float32 { return view.Get().bounds.X + inset }), style.Top(y), style.Width(func() float32 { return max(200, view.Get().bounds.W-2*inset) }), style.Height(height), style.Radius(12), style.Overflow(style.Clip), style.Background(pal.Popover), style.BorderWidth(1), style.BorderColor(pal.PopoverEdge), style.Shadow(style.BoxShadow{X: 0, Y: 1, Blur: 3, Spread: 0, Color: near}, style.BoxShadow{X: 0, Y: 12, Blur: 32, Spread: 0, Color: far})).Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Height(header), style.NoShrink(true), style.Padding(0, 8, 0, 14), style.Gap(6), style.Align(style.Center), style.BorderColor(pal.Separator), style.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text(part(0)).Style(style.FontSize(widget.FontSize(12)), style.FontWeight(600), style.SingleLine(true), style.Shrink(1))
				ui.Text(part(1)).Style(style.FontSize(widget.FontSize(12)), style.TextColor(pal.Muted), style.SingleLine(true), style.Shrink(2))
				ui.Box().Style(style.Grow(1))
				if tools != nil {
					tools()
				}
				widget.GlyphButton(glyph.Close, closeLabel, "Close", false, false).OnClick(a.do(close))
			})
			ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Overflow(style.Clip)).Children(content)
		})
	})
}

type action struct {
	label string
	fn    func()
}

func (a *App) banner(bg style.Color, msg string, actions []action) {
	ui.Row().Style(style.Width(style.Fill), style.Padding(6, 12), style.Gap(8), style.Align(style.Center), style.Background(bg)).Children(func() {
		ui.Text(msg).Style(style.FontSize(widget.FontSize(12)), style.Grow(1), style.Shrink(1))
		for _, ac := range actions {
			ui.Button(ac.label).OnClick(a.do(ac.fn))
		}
	})
}

func (a *App) message(title, detail, button string, fn func()) {
	ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(8), style.Padding(24)).Children(func() {
		ui.Text(title).Style(style.FontSize(widget.FontSize(16)), style.FontWeight(style.Bold))
		ui.Text(detail).Style(style.TextColor(theme.Of().Muted), style.MaxWidth(520), style.TextAlign(style.Center))
		if button != "" {
			ui.Button(button).OnClick(a.do(fn))
		}
	})
}

// gutterSeparator draws GoLand's line between the gutter and the text, where
// the editor's gutter ends: its numbers, change bars and fold markers.
func (a *App) gutterSeparator(st *editor.State, ed ui.Element, view *ui.Signal[editorView]) {
	if st.LineNumbers == editor.LineNumbersOff {
		return
	}
	// Painted over the editor, not in an overlay, so that what opens over
	// the editor covers it.
	ed.DrawOver(func(p *ui.Painter, r ui.Rect) {
		x := ui.Untrack(view.Get).textX - 4
		p.Fill(ui.Rect{X: r.X + x, Y: r.Y, W: 1, H: r.H}, theme.Of().Separator, 0)
	})
	ui.Watch(func() float32 { return view.Get().textX }, func(_, _ float32) { ed.Repaint() })
}
