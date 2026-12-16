// INPUT: internal/platform.PDFDoc、internal/annotations 批注存储、internal/annotui 共享组件、internal/theme 与 locales。
// OUTPUT: Host、State、NewState 与 View：原生高清 PDF 阅读、缩放锚点保持、O(log N) 分页渲染、无闪白重载、护眼暗色、全文查找与就近荧光笔批注界面。
// POS: 原生 PDF 阅读与批注子系统，不依赖 internal/app 与窗口 API（快捷键由 internal/app keymap 统一分派）。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package pdfui

import (
	"fmt"
	"math"
	"slices"
	"sort"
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
	Translate      func(quote, contextText string, saveNote func(note string))
}

type pageDim struct {
	w, h float64
}

type renderKey struct {
	docGen      uint64
	page        int
	scaleBucket int // renderScale * 20 rounded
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
	docGen uint64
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

	// Prefix-sum layout cache so scrolling and anchor calculations run in O(log N).
	layoutVW    float32
	layoutZoom  float64
	layoutFit   bool
	layoutN     int
	pageTops    []float32
	pageWidths  []float32
	pageHeights []float32
	pageScales  []float64
	pageEls     []ui.Element
	hasAnchor   bool
	anchorPage  int
	anchorFrac  float64

	// Per-page bitmap and overlay signals avoid rebuilding or repainting all pages on scroll/render/drag.
	pageBmps       []*ui.Signal[*ui.Bitmap]
	pageOverlayRev []*ui.Signal[uint64]
	livePages      map[int]struct{} // pages whose pageBmps[p] is currently non-nil (bounded by O(maxCachedPages))
	visLo          int
	visHi          int
	cache          map[renderKey]*cachedPage
	useClock       uint64
	layoutRev      *ui.Signal[uint64]
	lastHost       Host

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
	findGen   uint64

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
	bmps := make([]*ui.Signal[*ui.Bitmap], n)
	ovRevs := make([]*ui.Signal[uint64], n)
	for i := range n {
		w, h := doc.PageSize(i)
		if w <= 0 || h <= 0 {
			w, h = 612, 792
		}
		pages[i] = pageDim{w: w, h: h}
		bmps[i] = ui.NewSignal[*ui.Bitmap](nil)
		ovRevs[i] = ui.NewSignal[uint64](0)
	}
	entries, _ := annotations.Load(path)
	st := &State{
		path:           path,
		doc:            doc,
		docGen:         1,
		pages:          pages,
		zoom:           ui.NewSignal(1.0),
		fitWidth:       ui.NewSignal(true),
		darkRead:       ui.NewSignal(false),
		viewW:          ui.NewSignal[float32](800),
		viewH:          ui.NewSignal[float32](600),
		curPage:        ui.NewSignal(0),
		scroll:         ui.NewScrollState(),
		pageBmps:       bmps,
		pageOverlayRev: ovRevs,
		livePages:      map[int]struct{}{},
		pageEls:        make([]ui.Element, n),
		cache:          map[renderKey]*cachedPage{},
		layoutRev:      ui.NewSignal[uint64](0),
		selPage:        -1,
		selRev:         ui.NewSignal[uint64](0),
		findOpen:       ui.NewSignal(false),
		findQuery:      ui.NewSignal(""),
		findIdx:        ui.NewSignal(0),
		findRev:        ui.NewSignal[uint64](0),
		annots:         entries,
		annotsRev:      ui.NewSignal[uint64](0),
		annotSidebar:   ui.NewSignal(len(entries) > 0),
		annotFilter:    ui.NewSignal(annotations.Color("")),
		annotFocused:   ui.NewSignal(""),
		annotEditor:    ui.NewSignal[*annotui.EditorState](nil),
	}
	st.ensureLayout(800, 1.0, true)
	return st
}

// Reload swaps the underlying PDF document after a file update on disk
// without clearing visible bitmaps first, preventing white flashes while
// updated pages re-render in the background.
func (st *State) Reload(doc platform.PDFDoc) {
	if st == nil || doc == nil {
		return
	}
	old := st.doc
	st.doc = doc
	st.docGen++
	n := doc.PageCount()
	pages := make([]pageDim, n)
	bmps := make([]*ui.Signal[*ui.Bitmap], n)
	ovRevs := make([]*ui.Signal[uint64], n)
	for i := range n {
		w, h := doc.PageSize(i)
		if w <= 0 || h <= 0 {
			w, h = 612, 792
		}
		pages[i] = pageDim{w: w, h: h}
		if i < len(st.pageBmps) {
			// Keep the previous rendered bitmap visible until the new docGen finishes rendering.
			bmps[i] = st.pageBmps[i]
		} else {
			bmps[i] = ui.NewSignal[*ui.Bitmap](nil)
		}
		if i < len(st.pageOverlayRev) {
			ovRevs[i] = st.pageOverlayRev[i]
		} else {
			ovRevs[i] = ui.NewSignal[uint64](0)
		}
	}
	for i := n; i < len(st.pageBmps); i++ {
		st.pageBmps[i].Set(nil)
		delete(st.livePages, i)
	}
	st.pages = pages
	st.pageBmps = bmps
	st.pageOverlayRev = ovRevs
	st.pageEls = make([]ui.Element, n)
	st.layoutN = -1 // force layout recalculation
	st.setSelection(-1, platform.PDFSelection{})
	if old != nil {
		old.Close()
	}
	if st.findOpen.Peek() && strings.TrimSpace(st.findQuery.Peek()) != "" {
		st.runFind(st.findQuery.Peek())
	}
	st.layoutRev.Set(st.layoutRev.Peek() + 1)
	st.requestVisiblePages(st.lastHost)
}

// Close releases the underlying native PDF document and cached bitmaps.
func (st *State) Close() {
	if st == nil || st.closed {
		return
	}
	st.closed = true
	for p := range st.livePages {
		if p < len(st.pageBmps) {
			st.pageBmps[p].Set(nil)
		}
	}
	st.livePages = nil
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

// PageBitmap returns the currently displayed bitmap for page (for tests).
func (st *State) PageBitmap(page int) *ui.Bitmap {
	if st == nil || page < 0 || page >= len(st.pageBmps) {
		return nil
	}
	return st.pageBmps[page].Peek()
}

// OpenFind shows the in-PDF search bar (invoked from app keymap/commands).
func (st *State) OpenFind() {
	if st != nil {
		st.findOpen.Set(true)
	}
}

// ZoomIn zooms the PDF view in while keeping the current reading anchor fixed.
func (st *State) ZoomIn() {
	if st != nil {
		st.zoomBy(0.15)
	}
}

// ZoomOut zooms the PDF view out while keeping the current reading anchor fixed.
func (st *State) ZoomOut() {
	if st != nil {
		st.zoomBy(-0.15)
	}
}

// CopySelection copies the active PDF text selection when present.
func (st *State) CopySelection(writeClipboard func(string)) bool {
	if st == nil || st.sel.Text == "" || writeClipboard == nil {
		return false
	}
	writeClipboard(st.sel.Text)
	return true
}

func (st *State) computeScale(page int, vw float32, zoom float64, fit bool) float64 {
	if page < 0 || page >= len(st.pages) {
		return 1
	}
	if fit {
		avail := float64(vw) - float64(canvasPadSide*2)
		if avail < 240 {
			avail = 240
		}
		if avail > 920 {
			avail = 920
		}
		sc := avail / st.pages[page].w
		return max(minZoom, min(maxZoom, sc))
	}
	return max(minZoom, min(maxZoom, zoom))
}

// ensureLayout rebuilds the O(N) prefix-sum page geometry table only when
// viewport width, zoom, fit-width mode, or page count actually changes.
func (st *State) ensureLayout(vw float32, zoom float64, fit bool) {
	if vw <= 0 {
		vw = 800
	}
	n := len(st.pages)
	if st.layoutN == n && st.layoutVW == vw && st.layoutZoom == zoom && st.layoutFit == fit && len(st.pageTops) == n {
		return
	}
	st.layoutN, st.layoutVW, st.layoutZoom, st.layoutFit = n, vw, zoom, fit
	st.pageTops = make([]float32, n)
	st.pageWidths = make([]float32, n)
	st.pageHeights = make([]float32, n)
	st.pageScales = make([]float64, n)
	y := canvasPadTop
	for i := range n {
		sc := st.computeScale(i, vw, zoom, fit)
		pw := float32(math.Round(st.pages[i].w * sc))
		ph := float32(math.Round(st.pages[i].h * sc))
		st.pageScales[i] = sc
		st.pageWidths[i] = pw
		st.pageHeights[i] = ph
		st.pageTops[i] = y
		y += ph + pageGap
	}
}

// PageAtY finds the 0-based page index containing vertical content offset y
// in O(log N) using the prefix-sum layout table.
func (st *State) PageAtY(y float32) int {
	n := len(st.pageTops)
	if n == 0 {
		return 0
	}
	idx := sort.Search(n, func(i int) bool {
		return st.pageTops[i]+st.pageHeights[i]+pageGap/2 > y
	})
	if idx >= n {
		return n - 1
	}
	return idx
}

// ScrollAnchor records the current page and normalized vertical offset [0..1]
// within that page for scrollY using the active layout table.
func (st *State) ScrollAnchor(scrollY float32) (page int, frac float64) {
	if len(st.pageTops) == 0 {
		return 0, 0
	}
	p := st.PageAtY(scrollY)
	h := st.pageHeights[p]
	if h <= 0 {
		return p, 0
	}
	f := float64(scrollY-st.pageTops[p]) / float64(h)
	if f < 0 {
		f = 0
	}
	if f > 1 {
		f = 1
	}
	return p, f
}

// TargetScrollY maps a (page, frac) reading anchor back to an absolute
// vertical scroll offset in the current layout table.
func (st *State) TargetScrollY(page int, frac float64) float32 {
	if len(st.pageTops) == 0 {
		return 0
	}
	page = max(0, min(page, len(st.pageTops)-1))
	y := st.pageTops[page] + float32(frac)*st.pageHeights[page]
	if y < 0 {
		return 0
	}
	return y
}

func (st *State) captureAnchor() {
	if len(st.pages) == 0 {
		return
	}
	st.ensureLayout(st.layoutVW, st.layoutZoom, st.layoutFit)
	st.anchorPage, st.anchorFrac = st.ScrollAnchor(st.scroll.Y())
	st.hasAnchor = true
}

func (st *State) applyAnchor() {
	if !st.hasAnchor || len(st.pages) == 0 {
		return
	}
	st.ensureLayout(st.viewW.Peek(), st.zoom.Peek(), st.fitWidth.Peek())
	targetY := st.TargetScrollY(st.anchorPage, st.anchorFrac)
	st.curPage.Set(max(0, min(st.anchorPage, len(st.pages)-1)))
	st.scrollEl.ScrollTo(0, targetY)
}

// VisiblePageRange returns the inclusive [lo, hi] range of pages near the
// viewport [scrollY, scrollY+vh] in O(log N).
func (st *State) VisiblePageRange(scrollY, vh float32) (int, int) {
	n := len(st.pageTops)
	if n == 0 {
		return 0, -1
	}
	topBound := scrollY - vh
	botBound := scrollY + vh*2
	lo := sort.Search(n, func(i int) bool {
		return st.pageTops[i]+st.pageHeights[i] >= topBound
	})
	hi := sort.Search(n, func(i int) bool {
		return st.pageTops[i] > botBound
	})
	if lo >= n {
		lo = n - 1
	}
	if hi >= n {
		hi = n - 1
	}
	return max(0, lo-1), min(n-1, hi+1)
}

func (st *State) updateCurrentPage(scrollY, vh float32) {
	if len(st.pageTops) == 0 {
		return
	}
	best := st.PageAtY(scrollY + vh*0.35)
	if best != st.curPage.Peek() {
		st.curPage.Set(best)
	}
}

func (st *State) scrollToPage(page int, normY float64) {
	if len(st.pages) == 0 {
		return
	}
	st.ensureLayout(st.viewW.Peek(), st.zoom.Peek(), st.fitWidth.Peek())
	page = max(0, min(page, len(st.pages)-1))
	targetY := st.pageTops[page] + float32(normY)*st.pageHeights[page] - 60
	if targetY < 0 {
		targetY = 0
	}
	st.curPage.Set(page)
	st.scrollEl.ScrollTo(0, targetY, ui.Smooth)
}

func (st *State) setPageBitmap(page int, bmp *ui.Bitmap) {
	if page < 0 || page >= len(st.pageBmps) {
		return
	}
	if st.pageBmps[page].Peek() != bmp {
		st.pageBmps[page].Set(bmp)
	}
	if bmp != nil {
		st.livePages[page] = struct{}{}
	} else {
		delete(st.livePages, page)
	}
}

func (st *State) bitmapStillCached(page int, bmp *ui.Bitmap) bool {
	if bmp == nil {
		return false
	}
	for k, cp := range st.cache {
		if k.page == page && cp.bmp == bmp {
			return true
		}
	}
	return false
}

func (st *State) releaseOffscreenBitmaps(visLo, visHi int) {
	for p := range st.livePages {
		if p >= visLo && p <= visHi {
			continue
		}
		if p >= len(st.pageBmps) || !st.bitmapStillCached(p, st.pageBmps[p].Peek()) {
			st.setPageBitmap(p, nil)
		}
	}
}

func (st *State) requestVisiblePages(host Host) {
	if st.closed || st.doc == nil || len(st.pages) == 0 {
		return
	}
	st.ensureLayout(st.viewW.Peek(), st.zoom.Peek(), st.fitWidth.Peek())
	lo, hi := st.VisiblePageRange(st.scroll.Y(), st.viewH.Peek())
	st.requestPagesInRange(lo, hi, host)
}

func (st *State) requestPagesInRange(lo, hi int, host Host) {
	if st.closed || st.doc == nil || len(st.pages) == 0 {
		return
	}
	st.visLo, st.visHi = lo, hi
	dark := st.darkRead.Peek()
	for p := lo; p <= hi; p++ {
		st.ensurePageRendered(p, st.pageScales[p], dark, lo, hi, host)
	}
	st.evictCache(lo, hi)
	st.releaseOffscreenBitmaps(lo, hi)
}

func (st *State) ensurePageRendered(page int, scale float64, dark bool, visLo, visHi int, host Host) {
	if st.closed || st.doc == nil || page < 0 || page >= len(st.pageBmps) {
		return
	}
	renderScale := scale * retinaMultiplier
	bucket := int(math.Round(renderScale * 20))
	gen := st.docGen
	key := renderKey{docGen: gen, page: page, scaleBucket: bucket, dark: dark}
	if cp, ok := st.cache[key]; ok {
		st.useClock++
		cp.lastUsed = st.useClock
		if cp.bmp != nil {
			st.setPageBitmap(page, cp.bmp)
		}
		return
	}
	st.useClock++
	cp := &cachedPage{loading: true, lastUsed: st.useClock}
	st.cache[key] = cp
	st.evictCache(visLo, visHi)
	doc := st.doc
	go func() {
		img, err := doc.RenderPage(page, renderScale, dark)
		var bmp *ui.Bitmap
		if err == nil && img != nil {
			bmp = ui.NewBitmap(img)
		}
		if host.Post != nil {
			host.Post(func() {
				if st.closed || st.doc != doc || st.docGen != gen {
					return
				}
				if cur, ok := st.cache[key]; ok && cur == cp {
					cur.loading = false
					cur.bmp = bmp
					if bmp != nil {
						st.setPageBitmap(page, bmp)
					}
					// Drop stale generations for this page once the fresh bitmap is shown.
					for k := range st.cache {
						if k.page == page && k.docGen < gen {
							delete(st.cache, k)
						}
					}
					st.evictCache(st.visLo, st.visHi)
					st.releaseOffscreenBitmaps(st.visLo, st.visHi)
				}
			})
		}
	}()
}

func (st *State) evictCache(visLo, visHi int) {
	if len(st.cache) <= maxCachedPages {
		return
	}
	type item struct {
		k       renderKey
		used    uint64
		visible bool
	}
	items := make([]item, 0, len(st.cache))
	for k, cp := range st.cache {
		if !cp.loading {
			items = append(items, item{
				k:       k,
				used:    cp.lastUsed,
				visible: k.page >= visLo && k.page <= visHi,
			})
		}
	}
	slices.SortFunc(items, func(a, b item) int {
		if a.visible != b.visible {
			if !a.visible {
				return -1 // evict off-screen pages first
			}
			return 1
		}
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
		k := items[i].k
		delete(st.cache, k)
		if (k.page < visLo || k.page > visHi) && k.page < len(st.pageBmps) {
			if !st.bitmapStillCached(k.page, st.pageBmps[k.page].Peek()) {
				st.setPageBitmap(k.page, nil)
			}
		}
	}
}

func (st *State) dirtyOverlay(pages ...int) {
	for _, p := range pages {
		if p >= 0 && p < len(st.pageOverlayRev) {
			st.pageOverlayRev[p].Set(st.pageOverlayRev[p].Peek() + 1)
		}
	}
}

func (st *State) dirtyHitPages(hits []platform.PDFSearchHit) {
	seen := map[int]struct{}{}
	for _, h := range hits {
		if _, ok := seen[h.Page]; !ok {
			seen[h.Page] = struct{}{}
			st.dirtyOverlay(h.Page)
		}
	}
}

func (st *State) setSelection(page int, sel platform.PDFSelection) {
	oldPage := st.selPage
	st.selPage = page
	st.sel = sel
	st.selRev.Set(st.selRev.Peek() + 1)
	if oldPage >= 0 && oldPage != page {
		st.dirtyOverlay(oldPage)
	}
	if page >= 0 {
		st.dirtyOverlay(page)
	}
}

func (st *State) annotationPage(id string) int {
	if id == "" {
		return -1
	}
	for _, e := range st.annots {
		if e.ID == id {
			return e.Page
		}
	}
	return -1
}

func (st *State) setFocusedAnnotation(id string) {
	oldID := st.annotFocused.Peek()
	if oldID == id {
		return
	}
	oldPage := st.annotationPage(oldID)
	newPage := st.annotationPage(id)
	st.annotFocused.Set(id)
	if oldPage >= 0 && oldPage != newPage {
		st.dirtyOverlay(oldPage)
	}
	if newPage >= 0 {
		st.dirtyOverlay(newPage)
	}
}

func (st *State) saveAnnotations(entries []annotations.Entry, affectedPage int) {
	annotations.SortEntries(entries)
	st.annots = entries
	st.annotsRev.Set(st.annotsRev.Peek() + 1)
	if affectedPage >= 0 {
		st.dirtyOverlay(affectedPage)
	}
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
	st.saveAnnotations(cur, page)
	st.setFocusedAnnotation(entry.ID)
	st.setSelection(-1, platform.PDFSelection{})
	if entry.Note != "" {
		st.annotSidebar.Set(true)
	}
}

func (st *State) updateAnnotation(id string, color annotations.Color, note string) {
	cur := append([]annotations.Entry(nil), st.annots...)
	page := -1
	for i := range cur {
		if cur[i].ID == id {
			cur[i].Color = annotations.NormalizeColor(color)
			cur[i].Note = strings.TrimSpace(note)
			cur[i].UpdatedAt = time.Now().UTC()
			page = cur[i].Page
			break
		}
	}
	st.saveAnnotations(cur, page)
}

func (st *State) deleteAnnotation(id string) {
	page := st.annotationPage(id)
	cur := slices.DeleteFunc(append([]annotations.Entry(nil), st.annots...), func(e annotations.Entry) bool {
		return e.ID == id
	})
	if st.annotFocused.Peek() == id {
		st.annotFocused.Set("")
	}
	st.saveAnnotations(cur, page)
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

func (st *State) applyFindHits(hits []platform.PDFSearchHit) {
	oldHits := st.findHits
	st.findHits = hits
	st.findIdx.Set(0)
	st.findRev.Set(st.findRev.Peek() + 1)
	st.dirtyHitPages(oldHits)
	st.dirtyHitPages(hits)
	if len(hits) > 0 {
		h := hits[0]
		y := 0.0
		if len(h.Rects) > 0 {
			y = h.Rects[0].Y
		}
		st.scrollToPage(h.Page, y)
	}
}

func (st *State) closeFind() {
	st.findGen++
	st.findOpen.Set(false)
	oldHits := st.findHits
	st.findHits = nil
	st.findIdx.Set(0)
	st.findRev.Set(st.findRev.Peek() + 1)
	st.dirtyHitPages(oldHits)
}

func (st *State) runFind(query string) {
	st.findGen++
	gen := st.findGen
	if st.doc == nil || strings.TrimSpace(query) == "" {
		st.applyFindHits(nil)
		return
	}
	doc := st.doc
	docGen := st.docGen
	post := st.lastHost.Post
	if post == nil {
		st.applyFindHits(doc.Find(query))
		return
	}
	go func() {
		hits := doc.Find(query)
		post(func() {
			if st.closed || st.doc != doc || st.docGen != docGen || st.findGen != gen {
				return
			}
			st.applyFindHits(hits)
		})
	}()
}

func (st *State) stepFind(delta int) {
	if len(st.findHits) == 0 {
		return
	}
	oldIdx := st.findIdx.Peek()
	idx := (oldIdx + delta + len(st.findHits)) % len(st.findHits)
	st.findIdx.Set(idx)
	if oldIdx >= 0 && oldIdx < len(st.findHits) {
		st.dirtyOverlay(st.findHits[oldIdx].Page)
	}
	h := st.findHits[idx]
	st.dirtyOverlay(h.Page)
	y := 0.0
	if len(h.Rects) > 0 {
		y = h.Rects[0].Y
	}
	st.scrollToPage(h.Page, y)
}

// View renders the full native PDF reader: toolbar, optional find bar,
// continuous page canvas with highlighter overlays, floating selection bar,
// collapsible annotation sidebar, and note modal.
func View(st *State, host Host, onFocus func(el ui.Element)) {
	st.lastHost = host
	pal := theme.Of()
	root := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).
		Focusable().FocusRing(false).Label(locales.PdfPreview())
	if onFocus != nil {
		onFocus(root)
	}
	root.Children(func() {
		st.toolbar(host)
		ui.Show(st.findOpen.Get, func() { st.findBar() })
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			canvasWrap := ui.Box().Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill))
			canvasWrap.Children(func() {
				scroll := ui.ScrollView().Key(st.path).Style(
					s.Width(s.Fill), s.Height(s.Fill),
					s.Background(pal.ReaderCanvas),
				).TrackScroll(st.scroll).Ref(&st.scrollEl)

				sz := scroll.Size()
				ui.Watch(sz.Get, func(cur, _ ui.Size) {
					changed := false
					if cur.Width > 0 && cur.Width != st.viewW.Peek() {
						if st.fitWidth.Peek() {
							st.captureAnchor()
						}
						st.viewW.Set(cur.Width)
						changed = true
					}
					if cur.Height > 0 && cur.Height != st.viewH.Peek() {
						st.viewH.Set(cur.Height)
						changed = true
					}
					if changed {
						st.requestVisiblePages(host)
					}
				})
				ui.Watch(st.scroll.Y, func(y, _ float32) {
					st.updateCurrentPage(y, st.viewH.Peek())
					st.requestVisiblePages(host)
				})
				ui.Watch(func() bool { return st.darkRead.Get() }, func(_, _ bool) {
					st.requestVisiblePages(host)
				})

				scroll.Children(func() {
					st.pagesColumn(host)
				})

				// Floating highlighter/translate pill positioned right above the selection.
				st.floatingSelectionBar(canvasWrap, host)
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
							st.setFocusedAnnotation(e.ID)
							y := 0.0
							if len(e.Rects) > 0 {
								y = e.Rects[0].Y
							}
							st.scrollToPage(e.Page, y)
						},
						func(e annotations.Entry) {
							st.setFocusedAnnotation(e.ID)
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
	st.captureAnchor()
	wasFit := st.fitWidth.Peek()
	base := st.zoom.Peek()
	if wasFit {
		st.ensureLayout(st.viewW.Peek(), base, true)
		p := max(0, min(st.curPage.Peek(), len(st.pageScales)-1))
		if len(st.pageScales) > 0 {
			base = st.pageScales[p]
		}
		st.fitWidth.Set(false)
	}
	next := max(minZoom, min(maxZoom, math.Round((base+delta)*20)/20))
	if !wasFit && next == base {
		st.hasAnchor = false
		return
	}
	st.zoom.Set(next)
}

func (st *State) floatingSelectionBar(container ui.Element, host Host) {
	ui.Dynamic(func() {
		_ = st.selRev.Get()
		if st.dragging || st.selPage < 0 || len(st.sel.Rects) == 0 || strings.TrimSpace(st.sel.Text) == "" {
			return
		}
		_ = st.scroll.Y()
		page, sel := st.selPage, st.sel
		var onTranslate func()
		if host.Translate != nil {
			onTranslate = func() {
				host.Translate(sel.Text, "", func(note string) {
					st.addAnnotation(page, sel, annotations.Blue, note)
				})
			}
		}
		cb := container.Bounds()
		barW := float32(280)
		left := (cb.W - barW) / 2
		top := float32(12)
		if cb.W > 0 && page < len(st.pageEls) {
			pb := st.pageEls[page].Bounds()
			if pb.W > 0 && pb.H > 0 {
				first := sel.Rects[0]
				last := sel.Rects[len(sel.Rects)-1]
				selCenterX := (pb.X - cb.X) + float32(first.X+first.W/2)*pb.W
				selTopY := (pb.Y - cb.Y) + float32(first.Y)*pb.H
				selBotY := (pb.Y - cb.Y) + float32(last.Y+last.H)*pb.H
				left = max(10, min(cb.W-barW-10, selCenterX-barW/2))
				if selTopY >= 44 {
					top = min(cb.H-44, selTopY-38)
				} else {
					top = min(cb.H-44, max(8, selBotY+8))
				}
			}
		}
		ui.Box().Style(
			s.Position(s.Absolute),
			s.Left(max(8, left)),
			s.Top(max(8, top)),
			s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: theme.Shade(.24)}),
		).Children(func() {
			annotui.SelectionBar(
				func(color annotations.Color) {
					st.addAnnotation(page, sel, color, "")
				},
				func() {
					st.pendingPage, st.pendingSel = page, sel
					st.annotEditor.Set(annotui.NewEditorState("", sel.Text, annotations.Yellow, ""))
				},
				onTranslate,
				func() {
					if host.WriteClipboard != nil {
						host.WriteClipboard(sel.Text)
					}
				},
			)
		})
	})
}

func (st *State) toolbar(host Host) {
	pal := theme.Of()
	ui.Row().Style(
		s.Width(s.Fill), s.Height(32), s.Padding(0, 10), s.Gap(4), s.Align(s.Center),
		s.Background(pal.Editor), s.BorderColor(pal.Separator), s.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		widget.IconButton(glyph.Back, locales.PdfPrevPage(), locales.PdfPrevPage(), false).OnClick(func() {
			if p := st.curPage.Peek(); p > 0 {
				st.scrollToPage(p-1, 0)
			}
		})
		ui.Text(func() string {
			_ = st.layoutRev.Get()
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
			st.captureAnchor()
			st.fitWidth.Set(!st.fitWidth.Peek())
		})
		widget.IconButton(glyph.Plus, locales.PdfZoomIn(), locales.PdfZoomIn(), false).OnClick(func() { st.zoomBy(0.15) })

		ui.Box().Style(s.Width(1), s.Height(14), s.Margin(0, 3), s.Background(pal.Separator))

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

		widget.IconButton(glyph.Search, locales.PdfFind(), locales.PdfFind(), false).OnClick(func() {
			if st.findOpen.Peek() {
				st.closeFind()
			} else {
				st.findOpen.Set(true)
			}
		})

		ui.Box().Style(s.Grow(1))

		if host.OpenExternal != nil {
			extBtn := ui.ButtonBase().Label(locales.ProjectDefaultApp()).Tooltip(locales.ProjectDefaultApp()).KeepFocus().Style(
				s.Width(24), s.Height(24), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(pal.Pill)),
			)
			extBtn.Children(func() { glyph.Draw(glyph.Link, 14, pal.Muted) })
			extBtn.OnClick(func() { host.OpenExternal(st.path) })
		}

		sideBtn := ui.ButtonBase().Label(locales.AnnotTitle()).Tooltip(locales.AnnotTitle()).KeepFocus().Style(
			s.Height(22), s.Padding(0, 8), s.Gap(5), s.Radius(4), s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				if st.annotSidebar.Get() {
					return s.Background(pal.SelectedRow)
				}
				return s.Hover(s.Background(pal.Pill))
			}),
		)
		sideBtn.Children(func() {
			glyph.Draw(glyph.GitOpen, 12, pal.Muted)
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
		in.OnShortcut(0, ui.KeyEscape, func() { st.closeFind() })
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
		closeBtn.OnClick(func() { st.closeFind() })
	})
}

func (st *State) pagesColumn(host Host) {
	pal := theme.Of()
	type layoutKey struct {
		vw     int
		zoom   int
		fit    bool
		nPages int
		rev    uint64
	}
	ui.DynamicOn(func() layoutKey {
		return layoutKey{
			vw:     int(math.Round(float64(st.viewW.Get()) / 8)),
			zoom:   int(math.Round(st.zoom.Get() * 100)),
			fit:    st.fitWidth.Get(),
			nPages: len(st.pages),
			rev:    st.layoutRev.Get(),
		}
	}, func(lk layoutKey) {
		vw := st.viewW.Peek()
		st.ensureLayout(vw, st.zoom.Peek(), lk.fit)

		col := ui.Column().Style(
			s.Width(s.Fill), s.Align(s.Center),
			s.Padding(canvasPadTop, canvasPadSide, canvasPadBottom, canvasPadSide),
			s.Gap(pageGap),
		)
		// Apply any pending zoom/resize anchor AFTER MyGo lays out the resized
		// page column (so ScrollTo is never clamped by the old contentH), then
		// request bitmaps for the newly visible pages.
		colSz := col.Size()
		ui.Watch(colSz.Get, func(cur, _ ui.Size) {
			if cur.Height <= 0 {
				return
			}
			if st.hasAnchor {
				st.applyAnchor()
				st.hasAnchor = false
			}
			st.requestVisiblePages(host)
		})
		col.Children(func() {
			for pageIdx := range st.pages {
				p := pageIdx
				pw, ph := st.pageWidths[p], st.pageHeights[p]
				pageCard := ui.Box().Key(p).Style(
					s.Width(pw), s.Height(ph), s.Radius(4), s.Overflow(s.Clip),
					s.Background(pal.Editor), s.BorderWidth(1), s.BorderColor(pal.ReaderPageBorder),
					s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: theme.Shade(.16)}),
					s.Cursor(s.CursorText),
				).Ref(&st.pageEls[p])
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
								st.setSelection(p, sel)
							} else {
								st.setSelection(-1, platform.PDFSelection{})
							}
							return
						}
						if entry, hit := st.hitAnnotation(p, nx, ny); hit {
							st.dragging = false
							st.setSelection(-1, platform.PDFSelection{})
							st.setFocusedAnnotation(entry.ID)
							st.annotEditor.Set(annotui.NewEditorState(entry.ID, entry.Quote, entry.Color, entry.Note))
							return
						}
						st.dragging = true
						st.dragPage = p
						st.dragX0, st.dragY0 = nx, ny
						st.setSelection(-1, platform.PDFSelection{})
					case ui.PointerMove:
						if !st.dragging || st.dragPage != p {
							return
						}
						if math.Hypot(nx-st.dragX0, ny-st.dragY0) < 0.004 {
							return
						}
						sel := st.doc.SelectRange(p, st.dragX0, st.dragY0, nx, ny)
						st.setSelection(p, sel)
					case ui.PointerRelease, ui.PointerCancel:
						if !st.dragging || st.dragPage != p {
							return
						}
						st.dragging = false
						if math.Hypot(nx-st.dragX0, ny-st.dragY0) >= 0.004 {
							sel := st.doc.SelectRange(p, st.dragX0, st.dragY0, nx, ny)
							if len(sel.Rects) > 0 {
								st.setSelection(p, sel)
							} else {
								st.setSelection(-1, platform.PDFSelection{})
							}
						} else {
							st.setSelection(-1, platform.PDFSelection{})
						}
					}
				})
				pageCard.Children(func() {
					// Each page subscribes ONLY to its own bitmap signal (O(1) per render).
					bmpSig := st.pageBmps[p]
					ui.DynamicOn(bmpSig.Get, func(bmp *ui.Bitmap) {
						if bmp != nil {
							ui.Image(bmp).Fit(ui.Contain).Style(s.Width(pw), s.Height(ph))
						}
					})
					// Overlay layer: subscribes ONLY to this page's overlay revision (O(1) repaint).
					overlay := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0)).PassThrough(true)
					ovSig := st.pageOverlayRev[p]
					ui.Effect(func() {
						_ = ovSig.Get()
						overlay.Repaint()
					})
					overlay.Draw(func(painter *ui.Painter, r ui.Rect) {
						focusedID := st.annotFocused.Peek()
						activeFind := st.findIdx.Peek()

						for _, e := range st.annots {
							if e.Page != p {
								continue
							}
							fill := annotui.Fill(e.Color)
							dot := annotui.Dot(e.Color)
							focused := focusedID != "" && focusedID == e.ID
							thick := float32(1.6)
							if focused {
								thick = 2.4
							} else if e.Note != "" {
								thick = 2.0
							}
							for _, nr := range e.Rects {
								box := ui.Rect{
									X: r.X + float32(nr.X)*r.W,
									Y: r.Y + float32(nr.Y)*r.H,
									W: float32(nr.W) * r.W,
									H: float32(nr.H) * r.H,
								}
								painter.Fill(box, fill, 2)
								line := ui.Rect{X: box.X, Y: box.Y + box.H - thick, W: box.W, H: thick}
								painter.Fill(line, dot, 0)
							}
						}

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
