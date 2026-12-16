package pdfui

import (
	"image"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"

	"revtrail/internal/platform"
)

type fakePDFDoc struct {
	pages int
	w, h  float64
}

func (f *fakePDFDoc) PageCount() int                  { return f.pages }
func (f *fakePDFDoc) PageSize(int) (float64, float64) { return f.w, f.h }
func (f *fakePDFDoc) RenderPage(int, float64, bool) (*image.RGBA, error) {
	return image.NewRGBA(image.Rect(0, 0, 16, 16)), nil
}
func (f *fakePDFDoc) SelectRange(int, float64, float64, float64, float64) platform.PDFSelection {
	return platform.PDFSelection{}
}
func (f *fakePDFDoc) SelectWord(int, float64, float64) platform.PDFSelection {
	return platform.PDFSelection{}
}
func (f *fakePDFDoc) Find(string) []platform.PDFSearchHit { return nil }
func (f *fakePDFDoc) Close()                              {}

func TestPDFZoomAndWidthChangePreserveAnchor(t *testing.T) {
	st := NewState("/tmp/book.pdf", &fakePDFDoc{pages: 40, w: 612, h: 792})
	defer st.Close()

	// Start at page 25, 42% down the page under fit-width (800px viewport).
	st.ensureLayout(800, 1.0, true)
	origY := st.TargetScrollY(25, 0.42)
	p0, f0 := st.ScrollAnchor(origY)
	if p0 != 25 || math.Abs(f0-0.42) > 0.01 {
		t.Fatalf("initial anchor = (%d, %.3f), want (25, 0.42)", p0, f0)
	}

	// Zoom to 200% fixed scale: remapped Y must land back on page 25 at 42%.
	st.ensureLayout(800, 2.0, false)
	zoomedY := st.TargetScrollY(p0, f0)
	if zoomedY <= origY {
		t.Fatalf("expected zoomed Y (%v) > orig Y (%v)", zoomedY, origY)
	}
	p1, f1 := st.ScrollAnchor(zoomedY)
	if p1 != 25 || math.Abs(f1-0.42) > 0.01 {
		t.Fatalf("after 200%% zoom anchor = (%d, %.3f), want (25, 0.42)", p1, f1)
	}

	// Resize viewport to 1100px in fit-width mode: anchor stays on page 25 at 42%.
	st.ensureLayout(1100, 1.0, true)
	resizedY := st.TargetScrollY(p1, f1)
	p2, f2 := st.ScrollAnchor(resizedY)
	if p2 != 25 || math.Abs(f2-0.42) > 0.01 {
		t.Fatalf("after width resize anchor = (%d, %.3f), want (25, 0.42)", p2, f2)
	}
}

func TestPDFBinarySearchVisibleRangeAndPageAtY(t *testing.T) {
	st := NewState("/tmp/big.pdf", &fakePDFDoc{pages: 500, w: 612, h: 792})
	defer st.Close()
	st.ensureLayout(800, 1.0, false)

	midY := st.TargetScrollY(250, 0.25)
	if got := st.PageAtY(midY); got != 250 {
		t.Fatalf("PageAtY(page 250) = %d, want 250", got)
	}
	lo, hi := st.VisiblePageRange(midY, 700)
	if lo > 250 || hi < 250 || hi-lo > 6 {
		t.Fatalf("unexpected visible range around page 250: [%d, %d]", lo, hi)
	}
}

func TestPDFReloadKeepsStaleBitmapUntilNewRender(t *testing.T) {
	st := NewState("/tmp/paper.pdf", &fakePDFDoc{pages: 2, w: 612, h: 792})
	defer st.Close()

	oldBmp := ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 10, 10)))
	st.pageBmps[0].Set(oldBmp)

	// Reload replaces the native document without blanking out the existing bitmap.
	st.Reload(&fakePDFDoc{pages: 2, w: 612, h: 792})
	if got := st.PageBitmap(0); got != oldBmp {
		t.Fatalf("Reload cleared visible page bitmap before new render finished: got %v, want %v", got, oldBmp)
	}
}
