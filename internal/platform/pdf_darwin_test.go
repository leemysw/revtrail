//go:build darwin

package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func buildTestPDF(text string, rotate int) []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	var offsets [6]int
	writeObj := func(num int, body string) {
		offsets[num] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", num, body)
	}
	stream := fmt.Sprintf("BT /F1 24 Tf 72 700 Td (%s) Tj ET", text)
	writeObj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	writeObj(2, "<< /Type /Pages /Kids [3 0 R] /Count 1 >>")
	rotStr := ""
	if rotate != 0 {
		rotStr = fmt.Sprintf(" /Rotate %d", rotate)
	}
	writeObj(3, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792]%s /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>", rotStr))
	writeObj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	writeObj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	xref := b.Len()
	b.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&b, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return []byte(b.String())
}

func TestOpenRenderSelectAndFindPDF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.pdf")
	if err := os.WriteFile(path, buildTestPDF("Hello Revtrail PDF", 0), 0o644); err != nil {
		t.Fatal(err)
	}

	doc, err := OpenPDF(path)
	if err != nil {
		t.Fatalf("OpenPDF failed: %v", err)
	}
	defer doc.Close()

	if doc.PageCount() != 1 {
		t.Fatalf("PageCount = %d, want 1", doc.PageCount())
	}
	w, h := doc.PageSize(0)
	if w != 612 || h != 792 {
		t.Fatalf("PageSize = (%v, %v), want (612, 792)", w, h)
	}

	img, err := doc.RenderPage(0, 1.0, false)
	if err != nil {
		t.Fatalf("RenderPage failed: %v", err)
	}
	if img.Bounds().Dx() != 612 || img.Bounds().Dy() != 792 {
		t.Fatalf("unexpected rendered bounds: %v", img.Bounds())
	}
	nonWhite := 0
	for i := 0; i+3 < len(img.Pix); i += 4 {
		if img.Pix[i] < 250 || img.Pix[i+1] < 250 || img.Pix[i+2] < 250 {
			nonWhite++
		}
	}
	if nonWhite == 0 {
		t.Fatal("rendered PDF page is completely blank")
	}

	darkImg, err := doc.RenderPage(0, 0.5, true)
	if err != nil {
		t.Fatalf("RenderPage dark failed: %v", err)
	}
	if darkImg.Pix[0] > 60 {
		t.Fatalf("expected dark inverted background pixel, got R=%d", darkImg.Pix[0])
	}

	hits := doc.Find("Revtrail")
	if len(hits) == 0 {
		t.Fatal("Find(\"Revtrail\") returned no hits")
	}
	if hits[0].Page != 0 || len(hits[0].Rects) == 0 {
		t.Fatalf("unexpected hit: %+v", hits[0])
	}

	// Drag across the text baseline near top-left (72, 700 in PDF points -> x ~0.11..0.55, y ~0.09..0.13)
	r := hits[0].Rects[0]
	sel := doc.SelectRange(0, r.X, r.Y+r.H/2, r.X+r.W, r.Y+r.H/2)
	if !strings.Contains(sel.Text, "Revtrail") || len(sel.Rects) == 0 {
		t.Fatalf("SelectRange = %+v, want text containing Revtrail with rects", sel)
	}
}

func TestRotatedPDFRenderNotBlank(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rot90.pdf")
	if err := os.WriteFile(path, buildTestPDF("Rotated Page", 90), 0o644); err != nil {
		t.Fatal(err)
	}
	doc, err := OpenPDF(path)
	if err != nil {
		t.Fatalf("OpenPDF rot90 failed: %v", err)
	}
	defer doc.Close()
	w, h := doc.PageSize(0)
	if w != 792 || h != 612 {
		t.Fatalf("rotated PageSize = (%v, %v), want (792, 612)", w, h)
	}
	img, err := doc.RenderPage(0, 1.0, false)
	if err != nil {
		t.Fatalf("RenderPage rot90 failed: %v", err)
	}
	nonWhite := 0
	for i := 0; i+3 < len(img.Pix); i += 4 {
		if img.Pix[i] < 250 || img.Pix[i+1] < 250 || img.Pix[i+2] < 250 {
			nonWhite++
		}
	}
	if nonWhite == 0 {
		t.Fatal("rendered 90-degree rotated PDF page is completely blank")
	}
}
