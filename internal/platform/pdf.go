// INPUT: 本地 PDF 文件路径。
// OUTPUT: PDFRect、PDFSelection、PDFSearchHit、PDFDoc 接口与 OpenPDF 入口。
// POS: 原生 PDF 渲染、文本选区与全文查找的平台接缝（macOS 经 PDFKit 实现，其他平台返回 ErrUnsupported）。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package platform

import "image"

// PDFRect is a normalized rectangle [0..1] in top-left display coordinates
// of a PDF page (after page rotation).
type PDFRect struct {
	X, Y, W, H float64
}

// PDFSelection is the text and per-line bounding rectangles selected on
// one PDF page.
type PDFSelection struct {
	Text  string
	Rects []PDFRect
}

// PDFSearchHit is one search match in a PDF document.
type PDFSearchHit struct {
	Page  int
	Text  string
	Rects []PDFRect
}

// PDFDoc is a platform-native PDF document capable of rendering pages,
// resolving drag selections into exact line rects, and searching text.
type PDFDoc interface {
	PageCount() int
	// PageSize returns the display width and height of page in PDF points
	// (with page rotation applied).
	PageSize(page int) (w, h float64)
	// RenderPage rasterizes page into an RGBA bitmap at scale pixels per
	// PDF point. When invertDark is true, a soft dark-reading color remap
	// is applied so white pages read comfortably in dark mode.
	RenderPage(page int, scale float64, invertDark bool) (*image.RGBA, error)
	// SelectRange selects text between two normalized top-left points [0..1].
	SelectRange(page int, x0, y0, x1, y1 float64) PDFSelection
	// SelectWord selects the word under a normalized top-left point [0..1].
	SelectWord(page int, x, y float64) PDFSelection
	// Find returns case-insensitive matches across the whole document.
	Find(query string) []PDFSearchHit
	Close()
}
