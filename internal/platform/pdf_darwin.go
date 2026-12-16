//go:build darwin

// INPUT: 本地 PDF 文件路径与 macOS PDFKit / CoreGraphics 框架。
// OUTPUT: OpenPDF：基于 purego/objc 封装 PDFDocument / PDFPage 的原生高清渲染、选区定位与全文查找。
// POS: macOS 原生 PDF 引擎，所有 ObjC/CoreGraphics 调用收口在 internal/platform。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package platform

import (
	"errors"
	"fmt"
	"image"
	"math"
	"runtime"
	"strings"
	"structs"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/ebitengine/purego/objc"
)

type cgPoint struct {
	_    structs.HostLayout
	X, Y float64
}

type cgSize struct {
	_    structs.HostLayout
	W, H float64
}

type cgRect struct {
	_      structs.HostLayout
	Origin cgPoint
	Size   cgSize
}

const (
	pdfDisplayBoxMedia int64  = 0
	pdfDisplayBoxCrop  int64  = 1
	cgAlphaPremulLast  uint32 = 1 // kCGImageAlphaPremultipliedLast
	cgInterpHigh       int32  = 3 // kCGInterpolationHigh
	maxRenderEdge             = 4096
)

var (
	pdfKitOnce sync.Once
	pdfKitErr  error

	cgColorSpaceCreateDeviceRGB func() uintptr
	cgColorSpaceRelease         func(uintptr)
	cgBitmapContextCreate       func(data unsafe.Pointer, width, height, bitsPerComponent, bytesPerRow uintptr, space uintptr, bitmapInfo uint32) uintptr
	cgContextRelease            func(uintptr)
	cgContextScaleCTM           func(ctx uintptr, sx, sy float64)
	cgContextSetInterpolation   func(ctx uintptr, quality int32)
	cgContextSetShouldAntialias func(ctx uintptr, should bool)
	cgContextSetSmoothFonts     func(ctx uintptr, should bool)
	autoreleasePoolPush         func() uintptr
	autoreleasePoolPop          func(uintptr)

	selAlloc              objc.SEL
	selRelease            objc.SEL
	selStringWithUTF8     objc.SEL
	selUTF8String         objc.SEL
	selFileURLWithPath    objc.SEL
	selInitWithURL        objc.SEL
	selPageCount          objc.SEL
	selPageAtIndex        objc.SEL
	selIndexForPage       objc.SEL
	selBoundsForBox       objc.SEL
	selRotation           objc.SEL
	selTransformContext   objc.SEL
	selDrawWithBoxToCtx   objc.SEL
	selSelectionFromTo    objc.SEL
	selSelectionForWord   objc.SEL
	selSelectionsByLine   objc.SEL
	selBoundsForPage      objc.SEL
	selString             objc.SEL
	selCount              objc.SEL
	selObjectAtIndex      objc.SEL
	selFindStringOptions  objc.SEL
	selPages              objc.SEL
	selRespondsToSelector objc.SEL
	clsNSString           objc.Class
	clsNSURL              objc.Class
	clsPDFDocument        objc.Class
)

func initPDFKit() error {
	pdfKitOnce.Do(func() {
		libObjc, err := purego.Dlopen("/usr/lib/libobjc.A.dylib", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			pdfKitErr = fmt.Errorf("load libobjc: %w", err)
			return
		}
		purego.RegisterLibFunc(&autoreleasePoolPush, libObjc, "objc_autoreleasePoolPush")
		purego.RegisterLibFunc(&autoreleasePoolPop, libObjc, "objc_autoreleasePoolPop")
		if _, err := purego.Dlopen("/System/Library/Frameworks/PDFKit.framework/PDFKit", purego.RTLD_GLOBAL|purego.RTLD_LAZY); err != nil {
			pdfKitErr = fmt.Errorf("load PDFKit: %w", err)
			return
		}
		cg, err := purego.Dlopen("/System/Library/Frameworks/CoreGraphics.framework/CoreGraphics", purego.RTLD_GLOBAL|purego.RTLD_LAZY)
		if err != nil {
			pdfKitErr = fmt.Errorf("load CoreGraphics: %w", err)
			return
		}
		purego.RegisterLibFunc(&cgColorSpaceCreateDeviceRGB, cg, "CGColorSpaceCreateDeviceRGB")
		purego.RegisterLibFunc(&cgColorSpaceRelease, cg, "CGColorSpaceRelease")
		purego.RegisterLibFunc(&cgBitmapContextCreate, cg, "CGBitmapContextCreate")
		purego.RegisterLibFunc(&cgContextRelease, cg, "CGContextRelease")
		purego.RegisterLibFunc(&cgContextScaleCTM, cg, "CGContextScaleCTM")
		purego.RegisterLibFunc(&cgContextSetInterpolation, cg, "CGContextSetInterpolationQuality")
		purego.RegisterLibFunc(&cgContextSetShouldAntialias, cg, "CGContextSetShouldAntialias")
		purego.RegisterLibFunc(&cgContextSetSmoothFonts, cg, "CGContextSetShouldSmoothFonts")

		clsNSString = objc.GetClass("NSString")
		clsNSURL = objc.GetClass("NSURL")
		clsPDFDocument = objc.GetClass("PDFDocument")
		if clsPDFDocument == 0 {
			pdfKitErr = errors.New("PDFDocument class unavailable")
			return
		}

		selAlloc = objc.RegisterName("alloc")
		selRelease = objc.RegisterName("release")
		selStringWithUTF8 = objc.RegisterName("stringWithUTF8String:")
		selUTF8String = objc.RegisterName("UTF8String")
		selFileURLWithPath = objc.RegisterName("fileURLWithPath:")
		selInitWithURL = objc.RegisterName("initWithURL:")
		selPageCount = objc.RegisterName("pageCount")
		selPageAtIndex = objc.RegisterName("pageAtIndex:")
		selIndexForPage = objc.RegisterName("indexForPage:")
		selBoundsForBox = objc.RegisterName("boundsForBox:")
		selRotation = objc.RegisterName("rotation")
		selTransformContext = objc.RegisterName("transformContext:forBox:")
		selDrawWithBoxToCtx = objc.RegisterName("drawWithBox:toContext:")
		selSelectionFromTo = objc.RegisterName("selectionFromPoint:toPoint:")
		selSelectionForWord = objc.RegisterName("selectionForWordAtPoint:")
		selSelectionsByLine = objc.RegisterName("selectionsByLine")
		selBoundsForPage = objc.RegisterName("boundsForPage:")
		selString = objc.RegisterName("string")
		selCount = objc.RegisterName("count")
		selObjectAtIndex = objc.RegisterName("objectAtIndex:")
		selFindStringOptions = objc.RegisterName("findString:withOptions:")
		selPages = objc.RegisterName("pages")
		selRespondsToSelector = objc.RegisterName("respondsToSelector:")
	})
	return pdfKitErr
}

func withAutoreleasePool(fn func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	pool := autoreleasePoolPush()
	defer autoreleasePoolPop(pool)
	fn()
}

type pdfPageMeta struct {
	box      cgRect
	boxKind  int64
	rotation int
	dispW    float64
	dispH    float64
}

type macPDFDoc struct {
	mu    sync.Mutex
	doc   objc.ID
	pages []pdfPageMeta
}

// OpenPDF opens a local PDF file using macOS PDFKit.
func OpenPDF(path string) (PDFDoc, error) {
	if err := initPDFKit(); err != nil {
		return nil, err
	}
	var (
		docID objc.ID
		pages []pdfPageMeta
	)
	withAutoreleasePool(func() {
		nsPath := objc.ID(clsNSString).Send(selStringWithUTF8, path)
		nsURL := objc.ID(clsNSURL).Send(selFileURLWithPath, nsPath)
		if nsURL == 0 {
			return
		}
		docID = objc.ID(clsPDFDocument).Send(selAlloc).Send(selInitWithURL, nsURL)
		if docID == 0 {
			return
		}
		n := int(objc.Send[uint64](docID, selPageCount))
		pages = make([]pdfPageMeta, n)
		for i := range n {
			p := docID.Send(selPageAtIndex, uint64(i))
			if p == 0 {
				continue
			}
			boxKind := pdfDisplayBoxCrop
			box := objc.Send[cgRect](p, selBoundsForBox, boxKind)
			if box.Size.W <= 0 || box.Size.H <= 0 {
				boxKind = pdfDisplayBoxMedia
				box = objc.Send[cgRect](p, selBoundsForBox, boxKind)
			}
			rot := normRotation(int(objc.Send[int64](p, selRotation)))
			dw, dh := box.Size.W, box.Size.H
			if rot == 90 || rot == 270 {
				dw, dh = dh, dw
			}
			pages[i] = pdfPageMeta{box: box, boxKind: boxKind, rotation: rot, dispW: dw, dispH: dh}
		}
	})
	if docID == 0 {
		return nil, fmt.Errorf("cannot open PDF: %s", path)
	}
	return &macPDFDoc{doc: docID, pages: pages}, nil
}

func normRotation(r int) int {
	r %= 360
	if r < 0 {
		r += 360
	}
	return r
}

func (d *macPDFDoc) PageCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return len(d.pages)
}

func (d *macPDFDoc) PageSize(page int) (float64, float64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if page < 0 || page >= len(d.pages) {
		return 0, 0
	}
	m := d.pages[page]
	return m.dispW, m.dispH
}

func (d *macPDFDoc) RenderPage(page int, scale float64, invertDark bool) (*image.RGBA, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.doc == 0 {
		return nil, errors.New("pdf document is closed")
	}
	if page < 0 || page >= len(d.pages) {
		return nil, fmt.Errorf("page %d out of range", page)
	}
	m := d.pages[page]
	if m.dispW <= 0 || m.dispH <= 0 {
		return nil, fmt.Errorf("page %d has empty dimensions", page)
	}
	if scale <= 0 {
		scale = 1
	}
	if m.dispW*scale > maxRenderEdge {
		scale = maxRenderEdge / m.dispW
	}
	if m.dispH*scale > maxRenderEdge {
		scale = maxRenderEdge / m.dispH
	}
	w := max(1, int(math.Round(m.dispW*scale)))
	h := max(1, int(math.Round(m.dispH*scale)))
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	// Fill white background before PDFKit draws page content.
	for i := 0; i < len(img.Pix); i++ {
		img.Pix[i] = 0xff
	}

	var renderErr error
	withAutoreleasePool(func() {
		p := d.doc.Send(selPageAtIndex, uint64(page))
		if p == 0 {
			renderErr = fmt.Errorf("missing page %d", page)
			return
		}
		cs := cgColorSpaceCreateDeviceRGB()
		if cs == 0 {
			renderErr = errors.New("CGColorSpaceCreateDeviceRGB failed")
			return
		}
		defer cgColorSpaceRelease(cs)
		ctx := cgBitmapContextCreate(unsafe.Pointer(&img.Pix[0]), uintptr(w), uintptr(h), 8, uintptr(img.Stride), cs, cgAlphaPremulLast)
		if ctx == 0 {
			renderErr = errors.New("CGBitmapContextCreate failed")
			return
		}
		defer cgContextRelease(ctx)
		cgContextSetInterpolation(ctx, cgInterpHigh)
		cgContextSetShouldAntialias(ctx, true)
		cgContextSetSmoothFonts(ctx, true)
		cgContextScaleCTM(ctx, scale, scale)
		if objc.Send[bool](p, selRespondsToSelector, selTransformContext) {
			p.Send(selTransformContext, ctx, m.boxKind)
		}
		p.Send(selDrawWithBoxToCtx, m.boxKind, ctx)
	})
	if renderErr != nil {
		return nil, renderErr
	}
	if invertDark {
		applySoftDarkInvert(img.Pix)
	}
	return img, nil
}

// applySoftDarkInvert remaps a white-paper RGBA page to a low-glare dark
// reading surface (#1E1F22 background, #DCE0E8 text) while keeping hues gentle.
func applySoftDarkInvert(pix []byte) {
	const (
		bgR, bgG, bgB = 30, 31, 34
		fgR, fgG, fgB = 220, 224, 232
	)
	for i := 0; i+3 < len(pix); i += 4 {
		r := 255 - int(pix[i])
		g := 255 - int(pix[i+1])
		b := 255 - int(pix[i+2])
		pix[i] = byte(bgR + (r*(fgR-bgR))/255)
		pix[i+1] = byte(bgG + (g*(fgG-bgG))/255)
		pix[i+2] = byte(bgB + (b*(fgB-bgB))/255)
	}
}

func (d *macPDFDoc) SelectRange(page int, x0, y0, x1, y1 float64) PDFSelection {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.doc == 0 || page < 0 || page >= len(d.pages) {
		return PDFSelection{}
	}
	m := d.pages[page]
	var out PDFSelection
	withAutoreleasePool(func() {
		p := d.doc.Send(selPageAtIndex, uint64(page))
		if p == 0 {
			return
		}
		pt0 := displayToPagePoint(m, clamp01(x0), clamp01(y0))
		pt1 := displayToPagePoint(m, clamp01(x1), clamp01(y1))
		sel := p.Send(selSelectionFromTo, pt0, pt1)
		out = extractSelection(sel, p, m)
	})
	return out
}

func (d *macPDFDoc) SelectWord(page int, x, y float64) PDFSelection {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.doc == 0 || page < 0 || page >= len(d.pages) {
		return PDFSelection{}
	}
	m := d.pages[page]
	var out PDFSelection
	withAutoreleasePool(func() {
		p := d.doc.Send(selPageAtIndex, uint64(page))
		if p == 0 {
			return
		}
		pt := displayToPagePoint(m, clamp01(x), clamp01(y))
		sel := p.Send(selSelectionForWord, pt)
		out = extractSelection(sel, p, m)
	})
	return out
}

func (d *macPDFDoc) Find(query string) []PDFSearchHit {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.doc == 0 {
		return nil
	}
	var hits []PDFSearchHit
	withAutoreleasePool(func() {
		nsQuery := objc.ID(clsNSString).Send(selStringWithUTF8, query)
		const caseInsensitive uint64 = 1 // NSCaseInsensitiveSearch
		arr := d.doc.Send(selFindStringOptions, nsQuery, caseInsensitive)
		if arr == 0 {
			return
		}
		n := int(objc.Send[uint64](arr, selCount))
		hits = make([]PDFSearchHit, 0, n)
		for i := range n {
			sel := arr.Send(selObjectAtIndex, uint64(i))
			if sel == 0 {
				continue
			}
			pgs := sel.Send(selPages)
			if pgs == 0 || objc.Send[uint64](pgs, selCount) == 0 {
				continue
			}
			p := pgs.Send(selObjectAtIndex, uint64(0))
			idx := int(objc.Send[uint64](d.doc, selIndexForPage, p))
			if idx < 0 || idx >= len(d.pages) {
				continue
			}
			ex := extractSelection(sel, p, d.pages[idx])
			if len(ex.Rects) > 0 {
				hits = append(hits, PDFSearchHit{Page: idx, Text: ex.Text, Rects: ex.Rects})
			}
		}
	})
	return hits
}

func (d *macPDFDoc) Close() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.doc != 0 {
		doc := d.doc
		d.doc = 0
		d.pages = nil
		withAutoreleasePool(func() {
			doc.Send(selRelease)
		})
	}
}

func extractSelection(sel, page objc.ID, m pdfPageMeta) PDFSelection {
	if sel == 0 || page == 0 {
		return PDFSelection{}
	}
	text := nsStringToGo(sel.Send(selString))
	if strings.TrimSpace(text) == "" {
		return PDFSelection{}
	}
	lines := sel.Send(selSelectionsByLine)
	var rects []PDFRect
	if lines != 0 {
		n := int(objc.Send[uint64](lines, selCount))
		rects = make([]PDFRect, 0, n)
		for i := range n {
			ls := lines.Send(selObjectAtIndex, uint64(i))
			if ls == 0 {
				continue
			}
			r := objc.Send[cgRect](ls, selBoundsForPage, page)
			if nr, ok := pageRectToDisplay(m, r); ok {
				rects = append(rects, nr)
			}
		}
	}
	if len(rects) == 0 {
		r := objc.Send[cgRect](sel, selBoundsForPage, page)
		if nr, ok := pageRectToDisplay(m, r); ok {
			rects = append(rects, nr)
		}
	}
	return PDFSelection{Text: text, Rects: rects}
}

func nsStringToGo(ns objc.ID) string {
	if ns == 0 {
		return ""
	}
	cstr := objc.Send[*byte](ns, selUTF8String)
	if cstr == nil {
		return ""
	}
	var n int
	for *(*byte)(unsafe.Add(unsafe.Pointer(cstr), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(cstr, n))
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// displayToPagePoint converts a normalized top-left point [0..1] on the
// rotated page image into PDF page coordinates (bottom-left origin).
func displayToPagePoint(m pdfPageMeta, u, v float64) cgPoint {
	bx, by, bw, bh := m.box.Origin.X, m.box.Origin.Y, m.box.Size.W, m.box.Size.H
	switch m.rotation {
	case 90:
		return cgPoint{X: bx + v*bw, Y: by + u*bh}
	case 180:
		return cgPoint{X: bx + (1-u)*bw, Y: by + v*bh}
	case 270:
		return cgPoint{X: bx + (1-v)*bw, Y: by + (1-u)*bh}
	default:
		return cgPoint{X: bx + u*bw, Y: by + (1-v)*bh}
	}
}

func pagePointToDisplay(m pdfPageMeta, x, y float64) (float64, float64) {
	bx, by, bw, bh := m.box.Origin.X, m.box.Origin.Y, m.box.Size.W, m.box.Size.H
	if bw <= 0 || bh <= 0 {
		return 0, 0
	}
	nx := (x - bx) / bw
	ny := (y - by) / bh
	switch m.rotation {
	case 90:
		return ny, nx
	case 180:
		return 1 - nx, ny
	case 270:
		return 1 - ny, 1 - nx
	default:
		return nx, 1 - ny
	}
}

func pageRectToDisplay(m pdfPageMeta, r cgRect) (PDFRect, bool) {
	if r.Size.W <= 0 || r.Size.H <= 0 || m.box.Size.W <= 0 || m.box.Size.H <= 0 {
		return PDFRect{}, false
	}
	u0, v0 := pagePointToDisplay(m, r.Origin.X, r.Origin.Y)
	u1, v1 := pagePointToDisplay(m, r.Origin.X+r.Size.W, r.Origin.Y+r.Size.H)
	x0, x1 := clamp01(min(u0, u1)), clamp01(max(u0, u1))
	y0, y1 := clamp01(min(v0, v1)), clamp01(max(v0, v1))
	if x1-x0 <= 0.0005 || y1-y0 <= 0.0005 {
		return PDFRect{}, false
	}
	return PDFRect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, true
}
