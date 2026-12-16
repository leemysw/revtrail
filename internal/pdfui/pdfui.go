// INPUT: internal/platform.PDFDoc、internal/annotations 批注存储、internal/annotui 共享组件、internal/theme 与 locales。
// OUTPUT: Host、State、NewState 与 View：原生高清 PDF 阅读、缩放、护眼暗色、全文查找与荧光笔划线批注界面。
// POS: 原生 PDF 阅读与批注子系统，不依赖 internal/app 与窗口 API。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package pdfui

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/annotations"
	"revtrail/internal/annotui"
	"revtrail/internal/glyph"
	"revtrail/internal/platform"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

const (
	pageGap          float32 = 18
	canvasPadTop     float32 = 20
	canvasPadSide    float32 = 28
	canvasPadBottom  float32 = 48
	minZoom          float64 = 0.5
	maxZoom          float64 = 3.0
	maxCachedPages           = 14
	retinaMultiplier float64 = 2.0
)

// Host bridges pdfui back to the enclosing application.
type Host struct {
	Post           func(func())
	WriteClipboard func(string)
	OpenExternal   func(path string)
	ShowBytes      func()
}

type pageDim struct {
	w, h float64
}

type renderKey struct {
	page        int
	scaleBucket int // scale * 20 rounded
	dark        bool
}

type cachedPage struct {
	bmp      *ui.Bitmap
	loading  bool
	lastUsed uint64
}

// State holds one editor group's reading, rendering, search, selection,
// and annotation state for a PDF document.
type State struct {
	path   string
	doc    platform.PDFDoc
	pages  []pageDim
	closed bool

	zoom     *ui.Signal[float64]
	fitWidth *ui.Signal[bool]
	darkRead *ui.Signal[bool]
	viewW    *ui.Signal[float32]
	viewH    *ui.Signal[float32]
	curPage  *ui.Signal[int]
	scroll   *ui.ScrollState
	scrollEl ui.Element

	cache     map[renderKey]*cachedPage
	useClock  uint64
	renderRev *ui.Signal[uint64]

	// Pointer drag selection state.
	dragging bool
	dragPage int
	dragX0   float64
	dragY0   float64
	selPage  int
	sel      platform.PDFSelection
	selRev   *ui.Signal[uint64]

	// Full-document search state.
	findOpen  *ui.Signal[bool]
	findQuery *ui.Signal[string]
	findHits  []platform.PDFSearchHit
	findIdx   *ui.Signal[int]
	findRev   *ui.Signal[uint64]

	// Persistent highlights and notes.
	annots       []annotations.Entry
	annotsRev    *ui.Signal[uint64]
	annotSidebar *ui.Signal[bool]
	annotFilter  *ui.Signal[annotations.Color]
	annotFocused *ui.Signal[string]
	annotEditor  *ui.Signal[*annotui.EditorState]
	pendingPage  int
	pendingSel   platform.PDFSelection
}

// NewState creates a PDF viewer state for an already opened platform.PDFDoc.
func NewState(path string, doc platform.PDFDoc) *State {
	n := doc.PageCount()
	pages := make([]pageDim, n)
	for i := range n {
		w, h := doc.PageSize(i)
		if w <= 0 || h <= 0 {
			w, h = 612, 792
		}
		pages[i] = pageDim{w: w, h: h}
	}
	entries, _ := annotations.Load(path)
	return &State{
		path:         path,
		doc:          doc,
		pages:        pages,
		zoom:         ui.NewSignal(1.0),
		fitWidth:     ui.NewSignal(true),
		darkRead:     ui.NewSignal(false),
		viewW:        ui.NewSignal[float32](800),
		viewH:        ui.NewSignal[float32](600),
		curPage:      ui.NewSignal(0),
		scroll:       ui.NewScrollState(),
		cache:        map[renderKey]*cachedPage{},
		renderRev:    ui.NewSignal[uint64](0),
		selPage:      -1,
		selRev:       ui.NewSignal[uint64](0),
		findOpen:     ui.NewSignal(false),
		findQuery:    ui.NewSignal(""),
		findIdx:      ui.NewSignal(0),
		findRev:      ui.NewSignal[uint64](0),
		annots:       entries,
		annotsRev:    ui.NewSignal[uint64](0),
		annotSidebar: ui.NewSignal(len(entries) > 0),
		annotFilter:  ui.NewSignal(annotations.Color("")),
		annotFocused: ui.NewSignal(""),
		annotEditor:  ui.NewSignal[*annotui.EditorState](nil),
	}
}

// Reload swaps the underlying PDF document after a file update on disk
// while keeping the user's current scroll position, zoom, and annotations.
func (st *State) Reload(doc platform.PDFDoc) {
	if st == nil || doc == nil {
		return
	}
	old := st.doc
	st.doc = doc
	n := doc.PageCount()
	pages := make([]pageDim, n)
	for i := range n {
		w, h := doc.PageSize(i)
		if w <= 0 || h <= 0 {
			w, h = 612, 792
		}
		pages[i] = pageDim{w: w, h: h}
	}
	st.pages = pages
	st.cache = map[renderKey]*cachedPage{}
	st.sel = platform.PDFSelection{}
	st.selPage = -1
	st.selRev.Set(st.selRev.Peek() + 1)
	if old != nil {
		old.Close()
	}
	if st.findOpen.Peek() && strings.TrimSpace(st.findQuery.Peek()) != "" {
		st.runFind(st.findQuery.Peek())
	}
	st.renderRev.Set(st.renderRev.Peek() + 1)
}

// Close releases the underlying native PDF document and cached bitmaps.
func (st *State) Close() {
	if st == nil || st.closed {
		return
	}
	st.closed = true
	st.cache = nil
	if st.doc != nil {
		st.doc.Close()
		st.doc = nil
	}
}

// Annotations returns the current loaded annotations (for tests).
func (st *State) Annotations() []annotations.Entry {
	if st == nil {
		return nil
	}
	return st.annots
}

func (st *State) pageScale(page int, vw float32) float64 {
	if page < 0 || page >= len(st.pages) {
		return 1
	}
	if st.fitWidth.Peek() {
		avail := float64(vw) - float64(canvasPadSide*2)
		if avail < 240 {
			avail = 240
		}
		// Keep a comfortable max reading measure on ultra-wide monitors.
		if avail > 920 {
			avail = 920
		}
		sc := avail / st.pages[page].w
		return max(minZoom, min(maxZoom, sc))
	}
	return max(minZoom, min(maxZoom, st.zoom.Peek()))
}

func (st *State) pageBoxSize(page int, vw float32) (float32, float32) {
	if page < 0 || page >= len(st.pages) {
		return 612, 792
	}
	sc := st.pageScale(page, vw)
	return float32(math.Round(st.pages[page].w * sc)), float32(math.Round(st.pages[page].h * sc))
}

func (st *State) pageTopY(page int, vw float32) float32 {
	y := canvasPadTop
	for i := 0; i < page && i < len(st.pages); i++ {
		_, h := st.pageBoxSize(i, vw)
		y += h + pageGap
	}
	return y
}

func (st *State) updateCurrentPage(scrollY, vw, vh float32) {
	if len(st.pages) == 0 {
		return
	}
	mid := scrollY + vh*0.35
	y := canvasPadTop
	best := len(st.pages) - 1
	for i := range st.pages {
		_, h := st.pageBoxSize(i, vw)
		if mid < y+h+pageGap/2 {
			best = i
			break
		}
		y += h + pageGap
	}
	if best != st.curPage.Peek() {
		st.curPage.Set(best)
	}
}

func (st *State) scrollToPage(page int, normY float64) {
	if len(st.pages) == 0 {
		return
	}
	page = max(0, min(page, len(st.pages)-1))
	vw := st.viewW.Peek()
	top := st.pageTopY(page, vw)
	_, ph := st.pageBoxSize(page, vw)
	targetY := top + float32(normY)*ph - 60
	if targetY < 0 {
		targetY = 0
	}
	st.curPage.Set(page)
	st.scrollEl.ScrollTo(0, targetY, ui.Smooth)
}

func (st *State) visiblePageRange(scrollY, vw, vh float32) (int, int) {
	if len(st.pages) == 0 {
		return 0, -1
	}
	lo, hi := 0, len(st.pages)-1
	y := canvasPadTop
	foundLo := false
	for i := range st.pages {
		_, h := st.pageBoxSize(i, vw)
		bot := y + h
		if !foundLo && bot >= scrollY-vh {
			lo = i
			foundLo = true
		}
		if y > scrollY+vh*2 {
			hi = i
			break
		}
		y = bot + pageGap
	}
	return max(0, lo-1), min(len(st.pages)-1, hi+1)
}

func (st *State) bitmapFor(page int, scale float64, dark bool, host Host) *ui.Bitmap {
	if st.closed || st.doc == nil {
		return nil
	}
	renderScale := scale * retinaMultiplier
	bucket := int(math.Round(renderScale * 20))
	key := renderKey{page: page, scaleBucket: bucket, dark: dark}
	if cp, ok := st.cache[key]; ok {
		st.useClock++
		cp.lastUsed = st.useClock
		if cp.bmp != nil {
			return cp.bmp
		}
		return st.fallbackBitmap(page, dark)
	}
	// Kick off async render on a background goroutine.
	st.useClock++
	cp := &cachedPage{loading: true, lastUsed: st.useClock}
	st.cache[key] = cp
	st.evictCache()
	doc := st.doc
	go func() {
		img, err := doc.RenderPage(page, renderScale, dark)
		var bmp *ui.Bitmap
		if err == nil && img != nil {
			bmp = ui.NewBitmap(img)
		}
		if host.Post != nil {
			host.Post(func() {
				if st.closed || st.doc != doc {
					return
				}
				if cur, ok := st.cache[key]; ok && cur == cp {
					cur.loading = false
					cur.bmp = bmp
					st.renderRev.Set(st.renderRev.Peek() + 1)
				}
			})
		}
	}()
	return st.fallbackBitmap(page, dark)
}

// fallbackBitmap returns a previously rendered bitmap for page at a
// different zoom level so zooming stays crisp without flashing blank.
func (st *State) fallbackBitmap(page int, dark bool) *ui.Bitmap {
	var best *cachedPage
	for k, cp := range st.cache {
		if k.page == page && k.dark == dark && cp.bmp != nil {
			if best == nil || cp.lastUsed > best.lastUsed {
				best = cp
			}
		}
	}
	if best != nil {
		return best.bmp
	}
	return nil
}

func (st *State) evictCache() {
	if len(st.cache) <= maxCachedPages {
		return
	}
	type item struct {
		k    renderKey
		used uint64
	}
	items := make([]item, 0, len(st.cache))
	for k, cp := range st.cache {
		if !cp.loading {
			items = append(items, item{k: k, used: cp.lastUsed})
		}
	}
	slices.SortFunc(items, func(a, b item) int {
		if a.used < b.used {
			return -1
		}
		if a.used > b.used {
			return 1
		}
		return 0
	})
	drop := len(st.cache) - maxCachedPages
	for i := 0; i < drop && i < len(items); i++ {
		delete(st.cache, items[i].k)
	}
}

func (st *State) saveAnnotations(entries []annotations.Entry) {
	annotations.SortEntries(entries)
	st.annots = entries
	st.annotsRev.Set(st.annotsRev.Peek() + 1)
	_ = annotations.Save(st.path, entries)
}

func (st *State) addAnnotation(page int, sel platform.PDFSelection, color annotations.Color, note string) {
	if len(sel.Rects) == 0 || strings.TrimSpace(sel.Text) == "" {
		return
	}
	rects := make([]annotations.Rect, len(sel.Rects))
	for i, r := range sel.Rects {
		rects[i] = annotations.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H}
	}
	now := time.Now().UTC()
	entry := annotations.Entry{
		ID:        annotations.NewID(),
		Kind:      annotations.KindPDF,
		Color:     annotations.NormalizeColor(color),
		Quote:     strings.TrimSpace(sel.Text),
		Page:      page,
		Rects:     rects,
		Note:      strings.TrimSpace(note),
		CreatedAt: now,
		UpdatedAt: now,
	}
	cur := append([]annotations.Entry(nil), st.annots...)
	cur = append(cur, entry)
	st.saveAnnotations(cur)
	st.annotFocused.Set(entry.ID)
	st.sel = platform.PDFSelection{}
	st.selPage = -1
	st.selRev.Set(st.selRev.Peek() + 1)
	if entry.Note != "" {
		st.annotSidebar.Set(true)
	}
}

func (st *State) updateAnnotation(id string, color annotations.Color, note string) {
	cur := append([]annotations.Entry(nil), st.annots...)
	for i := range cur {
		if cur[i].ID == id {
			cur[i].Color = annotations.NormalizeColor(color)
			cur[i].Note = strings.TrimSpace(note)
			cur[i].UpdatedAt = time.Now().UTC()
			break
		}
	}
	st.saveAnnotations(cur)
}

func (st *State) deleteAnnotation(id string) {
	cur := slices.DeleteFunc(append([]annotations.Entry(nil), st.annots...), func(e annotations.Entry) bool {
		return e.ID == id
	})
	if st.annotFocused.Peek() == id {
		st.annotFocused.Set("")
	}
	st.saveAnnotations(cur)
}

func (st *State) hitAnnotation(page int, nx, ny float64) (annotations.Entry, bool) {
	for i := len(st.annots) - 1; i >= 0; i-- {
		e := st.annots[i]
		if e.Page != page {
			continue
		}
		for _, r := range e.Rects {
			if nx >= r.X-0.004 && nx <= r.X+r.W+0.004 && ny >= r.Y-0.004 && ny <= r.Y+r.H+0.004 {
				return e, true
			}
		}
	}
	return annotations.Entry{}, false
}

func (st *State) runFind(query string) {
	if st.doc == nil || strings.TrimSpace(query) == "" {
		st.findHits = nil
		st.findIdx.Set(0)
		st.findRev.Set(st.findRev.Peek() + 1)
		return
	}
	st.findHits = st.doc.Find(query)
	st.findIdx.Set(0)
	st.findRev.Set(st.findRev.Peek() + 1)
	if len(st.findHits) > 0 {
		h := st.findHits[0]
		y := 0.0
		if len(h.Rects) > 0 {
			y = h.Rects[0].Y
		}
		st.scrollToPage(h.Page, y)
	}
}

func (st *State) stepFind(delta int) {
	if len(st.findHits) == 0 {
		return
	}
	idx := (st.findIdx.Peek() + delta + len(st.findHits)) % len(st.findHits)
	st.findIdx.Set(idx)
	h := st.findHits[idx]
	y := 0.0
	if len(h.Rects) > 0 {
		y = h.Rects[0].Y
	}
	st.scrollToPage(h.Page, y)
}

// View renders the full native PDF reader: toolbar, optional find bar,
// continuous page canvas with highlighter overlays, collapsible annotation
// sidebar, and note modal.
func View(st *State, host Host, onFocus func(el ui.Element)) {
	pal := theme.Of()
	root := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).
		Focusable().FocusRing(false).Label(locales.PdfPreview())
	root.OnShortcut(ui.Cmd, ui.KeyF, func() {
		st.findOpen.Set(true)
	})
	root.OnShortcut(ui.Cmd, ui.KeyC, func() {
		if st.sel.Text != "" && host.WriteClipboard != nil {
			host.WriteClipboard(st.sel.Text)
		}
	})
	root.OnShortcut(ui.Cmd, ui.KeyEqual, func() {
		st.zoomBy(0.15)
	})
	root.OnShortcut(ui.Cmd, ui.KeyMinus, func() {
		st.zoomBy(-0.15)
	})
	root.OnShortcut(ui.Cmd, ui.Key0, func() {
		st.fitWidth.Set(true)
		st.zoom.Set(1.0)
	})
	if onFocus != nil {
		onFocus(root)
	}
	root.Children(func() {
		st.toolbar(host)
		ui.Show(st.findOpen.Get, func() { st.findBar() })
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			scroll := ui.ScrollView().Key(st.path).Style(
				s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill),
				s.Background(pal.ReaderCanvas),
			).TrackScroll(st.scroll).Ref(&st.scrollEl)

			sz := scroll.Size()
			ui.Watch(sz.Get, func(cur, _ ui.Size) {
				if cur.Width > 0 && cur.Width != st.viewW.Peek() {
					st.viewW.Set(cur.Width)
				}
				if cur.Height > 0 && cur.Height != st.viewH.Peek() {
					st.viewH.Set(cur.Height)
				}
			})
			ui.Watch(st.scroll.Y, func(y, _ float32) {
				st.updateCurrentPage(y, st.viewW.Peek(), st.viewH.Peek())
			})

			scroll.Children(func() {
				st.pagesColumn(host)
			})

			ui.Show(st.annotSidebar.Get, func() {
				ui.Dynamic(func() {
					_ = st.annotsRev.Get()
					entries := st.annots
					focused := st.annotFocused.Get()
					annotui.Sidebar(
						entries,
						st.annotFilter,
						focused,
						func(e annotations.Entry) {
							st.annotFocused.Set(e.ID)
							y := 0.0
							if len(e.Rects) > 0 {
								y = e.Rects[0].Y
							}
							st.scrollToPage(e.Page, y)
						},
						func(e annotations.Entry) {
							st.annotFocused.Set(e.ID)
							st.annotEditor.Set(annotui.NewEditorState(e.ID, e.Quote, e.Color, e.Note))
						},
						func(e annotations.Entry) {
							st.deleteAnnotation(e.ID)
						},
						func() { st.annotSidebar.Set(false) },
					)
				})
			})
		})
	})

	ui.DynamicOn(st.annotEditor.Get, func(ed *annotui.EditorState) {
		if ed == nil {
			return
		}
		annotui.NoteModal(
			ed,
			func(color annotations.Color, note string) {
				if ed.EntryID == "" {
					st.addAnnotation(st.pendingPage, st.pendingSel, color, note)
				} else {
					st.updateAnnotation(ed.EntryID, color, note)
				}
				st.annotEditor.Set(nil)
			},
			func() {
				if ed.EntryID != "" {
					st.deleteAnnotation(ed.EntryID)
				}
				st.annotEditor.Set(nil)
			},
			func() { st.annotEditor.Set(nil) },
		)
	})
}

func (st *State) zoomBy(delta float64) {
	base := st.zoom.Peek()
	if st.fitWidth.Peek() {
		base = st.pageScale(st.curPage.Peek(), st.viewW.Peek())
		st.fitWidth.Set(false)
	}
	next := max(minZoom, min(maxZoom, math.Round((base+delta)*20)/20))
	st.zoom.Set(next)
}

func (st *State) toolbar(host Host) {
	pal := theme.Of()
	ui.Row().Style(
		s.Width(s.Fill), s.Height(34), s.Padding(0, 10), s.Gap(4), s.Align(s.Center),
		s.Background(pal.Editor), s.BorderColor(pal.Separator), s.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		// Page navigation
		widget.IconButton(glyph.Back, locales.PdfPrevPage(), locales.PdfPrevPage(), false).OnClick(func() {
			if p := st.curPage.Peek(); p > 0 {
				st.scrollToPage(p-1, 0)
			}
		})
		ui.Text(func() string {
			_ = st.renderRev.Get()
			total := len(st.pages)
			if total == 0 {
				return "0 / 0"
			}
			return fmt.Sprintf("%d / %d", st.curPage.Get()+1, total)
		}).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted), s.Padding(0, 4), s.SingleLine(true))
		widget.IconButton(glyph.Forward, locales.PdfNextPage(), locales.PdfNextPage(), false).OnClick(func() {
			if p := st.curPage.Peek(); p+1 < len(st.pages) {
				st.scrollToPage(p+1, 0)
			}
		})

		ui.Box().Style(s.Width(1), s.Height(14), s.Margin(0, 3), s.Background(pal.Separator))

		// Zoom controls
		widget.IconButton(glyph.Minus, locales.PdfZoomOut(), locales.PdfZoomOut(), false).OnClick(func() { st.zoomBy(-0.15) })
		fitBtn := ui.ButtonBase().Label(locales.PdfFitWidth()).Tooltip(locales.PdfFitWidth()).KeepFocus().Style(
			s.Height(22), s.Padding(0, 6), s.Radius(4), s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				if st.fitWidth.Get() {
					return s.Background(pal.SelectedRow)
				}
				return s.Hover(s.Background(pal.Pill))
			}),
		)
		fitBtn.Children(func() {
			ui.Text(func() string {
				if st.fitWidth.Get() {
					return locales.PdfFitWidth()
				}
				return fmt.Sprintf("%d%%", int(math.Round(st.zoom.Get()*100)))
			}).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted), s.SingleLine(true))
		})
		fitBtn.OnClick(func() {
			st.fitWidth.Set(!st.fitWidth.Peek())
		})
		widget.IconButton(glyph.Plus, locales.PdfZoomIn(), locales.PdfZoomIn(), false).OnClick(func() { st.zoomBy(0.15) })

		ui.Box().Style(s.Width(1), s.Height(14), s.Margin(0, 3), s.Background(pal.Separator))

		// Soft dark reading invert toggle
		darkBtn := ui.ButtonBase().Label(locales.PdfNightMode()).Tooltip(locales.PdfNightMode()).KeepFocus().Style(
			s.Height(22), s.Padding(0, 7), s.Radius(4), s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				if st.darkRead.Get() {
					return s.Background(pal.SelectedRow)
				}
				return s.Hover(s.Background(pal.Pill))
			}),
		)
		darkBtn.Children(func() {
			ui.Text(locales.PdfNightMode()).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted), s.SingleLine(true))
		})
		darkBtn.OnClick(func() { st.darkRead.Set(!st.darkRead.Peek()) })

		// Search button
		widget.IconButton(glyph.Search, locales.PdfFind(), locales.PdfFind(), false).OnClick(func() {
			st.findOpen.Set(!st.findOpen.Peek())
		})

		ui.Box().Style(s.Grow(1))

		// Floating highlighter selection bar when text is selected on a PDF page.
		ui.Dynamic(func() {
			_ = st.selRev.Get()
			if st.dragging || st.selPage < 0 || len(st.sel.Rects) == 0 || strings.TrimSpace(st.sel.Text) == "" {
				return
			}
			page, sel := st.selPage, st.sel
			annotui.SelectionBar(
				func(color annotations.Color) {
					st.addAnnotation(page, sel, color, "")
				},
				func() {
					st.pendingPage, st.pendingSel = page, sel
					st.annotEditor.Set(annotui.NewEditorState("", sel.Text, annotations.Yellow, ""))
				},
				func() {
					if host.WriteClipboard != nil {
						host.WriteClipboard(sel.Text)
					}
				},
			)
		})

		ui.Box().Style(s.Grow(1))

		// Open externally
		if host.OpenExternal != nil {
			extBtn := ui.ButtonBase().Label(locales.ProjectDefaultApp()).Tooltip(locales.ProjectDefaultApp()).KeepFocus().Style(
				s.Width(24), s.Height(24), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(pal.Pill)),
			)
			extBtn.Children(func() { glyph.Draw(glyph.Link, 14, pal.Muted) })
			extBtn.OnClick(func() { host.OpenExternal(st.path) })
		}

		// Toggle annotations sidebar
		sideBtn := ui.ButtonBase().Label(locales.AnnotTitle()).Tooltip(locales.AnnotTitle()).KeepFocus().Style(
			s.Height(24), s.Padding(0, 8), s.Gap(5), s.Radius(4), s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				if st.annotSidebar.Get() {
					return s.Background(pal.SelectedRow)
				}
				return s.Hover(s.Background(pal.Pill))
			}),
		)
		sideBtn.Children(func() {
			ui.Box().Style(s.Width(8), s.Height(8), s.Radius(4), s.Background(pal.HighlightYellowDot))
			ui.Text(locales.AnnotTitle()).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Text), s.SingleLine(true))
			ui.Dynamic(func() {
				_ = st.annotsRev.Get()
				if n := len(st.annots); n > 0 {
					ui.Box().Style(s.Padding(0, 5), s.Radius(8), s.Background(pal.Pill)).Children(func() {
						ui.Text(strconv.Itoa(n)).Style(s.FontSize(widget.FontSize(10)), s.TextColor(pal.Muted), s.SingleLine(true))
					})
				}
			})
		})
		sideBtn.OnClick(func() { st.annotSidebar.Set(!st.annotSidebar.Peek()) })
	})
}

func (st *State) findBar() {
	pal := theme.Of()
	ui.Row().Style(
		s.Width(s.Fill), s.Height(34), s.Padding(0, 12), s.Gap(6), s.Align(s.Center),
		s.Background(pal.Toolbar), s.BorderColor(pal.Separator), s.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		glyph.Draw(glyph.Search, 14, pal.Muted)
		in := ui.TextInput(st.findQuery).Placeholder(locales.PdfFindPlaceholder()).OnSubmit(func() { st.stepFind(1) })
		in.Label(locales.PdfFind()).AutoFocus().Style(s.Width(240), s.Height(24), s.FontSize(widget.FontSize(12)))
		in.OnShortcut(0, ui.KeyEscape, func() {
			st.findOpen.Set(false)
			st.findHits = nil
			st.findRev.Set(st.findRev.Peek() + 1)
		})
		ui.Watch(st.findQuery.Get, func(q, _ string) {
			st.runFind(q)
		})
		ui.Text(func() string {
			_ = st.findRev.Get()
			if strings.TrimSpace(st.findQuery.Get()) == "" {
				return ""
			}
			if len(st.findHits) == 0 {
				return locales.PdfNoMatches()
			}
			return fmt.Sprintf("%d / %d", st.findIdx.Get()+1, len(st.findHits))
		}).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted), s.SingleLine(true))
		widget.IconButton(glyph.ChangeUp, locales.PdfPrevPage(), locales.PdfPrevPage(), false).OnClick(func() { st.stepFind(-1) })
		widget.IconButton(glyph.ChangeDown, locales.PdfNextPage(), locales.PdfNextPage(), false).OnClick(func() { st.stepFind(1) })
		ui.Box().Style(s.Grow(1))
		closeBtn := ui.ButtonBase().Label(locales.Close()).Style(
			s.Width(22), s.Height(22), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
			s.Hover(s.Background(pal.Pill)),
		)
		closeBtn.Children(func() { glyph.Draw(glyph.CloseSmall, 14, pal.Muted) })
		closeBtn.OnClick(func() {
			st.findOpen.Set(false)
			st.findHits = nil
			st.findRev.Set(st.findRev.Peek() + 1)
		})
	})
}

func (st *State) pagesColumn(host Host) {
	pal := theme.Of()
	type layoutKey struct {
		vw     int
		zoom   int
		fit    bool
		dark   bool
		nPages int
	}
	ui.DynamicOn(func() layoutKey {
		_ = st.renderRev.Get()
		return layoutKey{
			vw:     int(math.Round(float64(st.viewW.Get()) / 8)),
			zoom:   int(math.Round(st.zoom.Get() * 100)),
			fit:    st.fitWidth.Get(),
			dark:   st.darkRead.Get(),
			nPages: len(st.pages),
		}
	}, func(lk layoutKey) {
		vw := st.viewW.Peek()
		ui.Column().Style(
			s.Width(s.Fill), s.Align(s.Center),
			s.Padding(canvasPadTop, canvasPadSide, canvasPadBottom, canvasPadSide),
			s.Gap(pageGap),
		).Children(func() {
			for pageIdx := range st.pages {
				p := pageIdx
				pw, ph := st.pageBoxSize(p, vw)
				scale := st.pageScale(p, vw)
				pageCard := ui.Box().Key(p).Style(
					s.Width(pw), s.Height(ph), s.Radius(4), s.Overflow(s.Clip),
					s.Background(pal.Editor), s.BorderWidth(1), s.BorderColor(pal.ReaderPageBorder),
					s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: theme.Shade(.16)}),
					s.Cursor(s.CursorText),
				)
				pageCard.OnPointer(func(ev ui.PointerEvent) {
					if pw <= 0 || ph <= 0 {
						return
					}
					nx := max(0, min(1, float64(ev.X)/float64(pw)))
					ny := max(0, min(1, float64(ev.Y)/float64(ph)))
					switch ev.Kind {
					case ui.PointerPress:
						if ev.Button != 0 {
							return
						}
						if ev.Clicks >= 2 {
							sel := st.doc.SelectWord(p, nx, ny)
							st.dragging = false
							if len(sel.Rects) > 0 {
								st.selPage, st.sel = p, sel
							} else {
								st.selPage, st.sel = -1, platform.PDFSelection{}
							}
							st.selRev.Set(st.selRev.Peek() + 1)
							return
						}
						if entry, hit := st.hitAnnotation(p, nx, ny); hit {
							st.dragging = false
							st.selPage, st.sel = -1, platform.PDFSelection{}
							st.selRev.Set(st.selRev.Peek() + 1)
							st.annotFocused.Set(entry.ID)
							st.annotEditor.Set(annotui.NewEditorState(entry.ID, entry.Quote, entry.Color, entry.Note))
							return
						}
						st.dragging = true
						st.dragPage = p
						st.dragX0, st.dragY0 = nx, ny
						st.selPage, st.sel = -1, platform.PDFSelection{}
						st.selRev.Set(st.selRev.Peek() + 1)
					case ui.PointerMove:
						if !st.dragging || st.dragPage != p {
							return
						}
						if math.Hypot(nx-st.dragX0, ny-st.dragY0) < 0.004 {
							return
						}
						sel := st.doc.SelectRange(p, st.dragX0, st.dragY0, nx, ny)
						st.selPage, st.sel = p, sel
						st.selRev.Set(st.selRev.Peek() + 1)
					case ui.PointerRelease, ui.PointerCancel:
						if !st.dragging || st.dragPage != p {
							return
						}
						st.dragging = false
						if math.Hypot(nx-st.dragX0, ny-st.dragY0) >= 0.004 {
							sel := st.doc.SelectRange(p, st.dragX0, st.dragY0, nx, ny)
							if len(sel.Rects) > 0 {
								st.selPage, st.sel = p, sel
							} else {
								st.selPage, st.sel = -1, platform.PDFSelection{}
							}
						}
						st.selRev.Set(st.selRev.Peek() + 1)
					}
				})
				pageCard.Children(func() {
					// Rendered page bitmap (lazy-loaded near the visible viewport).
					ui.Dynamic(func() {
						_ = st.renderRev.Get()
						scrollY := st.scroll.Y()
						lo, hi := st.visiblePageRange(scrollY, vw, st.viewH.Peek())
						if p < lo || p > hi {
							return
						}
						if bmp := st.bitmapFor(p, scale, lk.dark, host); bmp != nil {
							ui.Image(bmp).Fit(ui.Contain).Style(s.Width(pw), s.Height(ph))
						}
					})
					// Overlay layer: saved highlighter marks, search matches, and active drag selection.
					overlay := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).PassThrough(true)
					ui.Effect(func() {
						_ = st.annotsRev.Get()
						_ = st.selRev.Get()
						_ = st.findRev.Get()
						_ = st.annotFocused.Get()
						_ = st.findIdx.Get()
						overlay.Repaint()
					})
					overlay.Draw(func(painter *ui.Painter, r ui.Rect) {
						focusedID := st.annotFocused.Peek()
						activeFind := st.findIdx.Peek()

						// 1. Saved highlighter annotations
						for _, e := range st.annots {
							if e.Page != p {
								continue
							}
							fill := annotui.Fill(e.Color)
							dot := annotui.Dot(e.Color)
							if focusedID != "" && focusedID == e.ID {
								fill = dot.Alpha(0.42)
							}
							for _, nr := range e.Rects {
								box := ui.Rect{
									X: r.X + float32(nr.X)*r.W,
									Y: r.Y + float32(nr.Y)*r.H,
									W: float32(nr.W) * r.W,
									H: float32(nr.H) * r.H,
								}
								painter.Fill(box, fill, 2.5)
								if e.Note != "" {
									line := ui.Rect{X: box.X, Y: box.Y + box.H - 1.5, W: box.W, H: 1.5}
									painter.Fill(line, dot, 0)
								}
							}
						}

						// 2. Search hits
						for idx, h := range st.findHits {
							if h.Page != p {
								continue
							}
							c := pal.PDFSearchMatch
							if idx == activeFind {
								c = pal.PDFSearchCurrent
							}
							for _, nr := range h.Rects {
								box := ui.Rect{
									X: r.X + float32(nr.X)*r.W,
									Y: r.Y + float32(nr.Y)*r.H,
									W: float32(nr.W) * r.W,
									H: float32(nr.H) * r.H,
								}
								painter.Fill(box, c, 2)
							}
						}

						// 3. Active drag selection
						if st.selPage == p && len(st.sel.Rects) > 0 {
							for _, nr := range st.sel.Rects {
								box := ui.Rect{
									X: r.X + float32(nr.X)*r.W,
									Y: r.Y + float32(nr.Y)*r.H,
									W: float32(nr.W) * r.W,
									H: float32(nr.H) * r.H,
								}
								painter.Fill(box, pal.PDFSelection, 2)
							}
						}
					})
				})
			}
		})
	})
}
