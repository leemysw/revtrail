package app

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"revtrail/internal/annotations"
)

const minimalPDF = "%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n"

func buildValidTestPDF(text string) string {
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
	writeObj(3, "<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>")
	writeObj(4, fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(stream), stream))
	writeObj(5, "<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	xref := b.Len()
	b.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&b, "%010d 00000 n \n", offsets[i])
	}
	fmt.Fprintf(&b, "trailer\n<< /Size 6 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", xref)
	return b.String()
}

func TestPDFFileOpensInPreviewAndSwitchesToHex(t *testing.T) {
	root := gitRepo(t, map[string]string{
		"broken.pdf": minimalPDF,
		"paper.pdf":  buildValidTestPDF("Hello Revtrail PDF"),
	})
	h := newHarness(t, root)

	// Valid PDF opens native reader on macOS with highlights sidebar support.
	paper := h.open("paper.pdf")
	h.frame()
	if !paper.pdf {
		t.Fatalf("expected paper.pdf to be recognized as PDF, got kind=%v err=%v", paper.kind, paper.err)
	}
	if !h.a.canViewBytes(paper.path) {
		t.Fatal("PDF file should allow switching to hex viewer")
	}
	pv := h.a.focus.pdfViews[paper.path]
	if pv == nil {
		t.Fatal("expected group to hold pdfView entry")
	}
	if runtime.GOOS == "darwin" {
		if pv.native == nil {
			t.Fatal("expected native PDFKit reader on macOS for valid PDF")
		}
		if !h.tt.HasText("1 / 1") || !h.tt.HasText("Highlights & Notes") {
			t.Fatalf("expected native PDF toolbar controls: %q", h.tt.Texts())
		}
	}

	// Minimal/invalid PDF falls back cleanly and allows switching to hex bytes.
	broken := h.open("broken.pdf")
	h.frame()
	if !broken.pdf {
		t.Fatalf("expected broken.pdf to be recognized as PDF header")
	}
	if !h.tt.HasText("The PDF preview cannot show here") {
		t.Fatalf("PDF fallback preview missing: %q", h.tt.Texts())
	}
	if err := h.tt.Click("Show File Bytes"); err != nil {
		t.Fatalf("could not click Show File Bytes: %v", err)
	}
	h.frame()
	if !h.a.focus.hexPreview[broken.path] {
		t.Fatal("expected hexPreview to be enabled after clicking Show File Bytes")
	}
	delete(h.a.focus.hexPreview, broken.path)
	h.frame()
	if !h.tt.HasText("The PDF preview cannot show here") {
		t.Fatalf("expected PDF preview to return after leaving hex view: %q", h.tt.Texts())
	}

	h.a.closeTab(h.a.focus, broken.path)
	if h.a.focus.pdfViews[broken.path] != nil {
		t.Fatal("closing tab kept pdfView")
	}
	h.a.closeTab(h.a.focus, paper.path)
	if h.a.focus.pdfViews[paper.path] != nil {
		t.Fatal("closing tab kept native pdfView")
	}
}

func TestPDFNonPDFContentFallsBackToRegularRead(t *testing.T) {
	root := gitRepo(t, map[string]string{
		"notes.pdf": "just plain text\n",
		"empty.pdf": "",
	})
	h := newHarness(t, root)

	for _, name := range []string{"notes.pdf", "empty.pdf"} {
		d := h.open(name)
		h.frame()
		if d.pdf {
			t.Fatalf("%s should not be treated as a binary PDF", name)
		}
		if d.buf == nil {
			t.Fatalf("%s should open as a text document", name)
		}
	}
}

func TestPDFReloadSplitMoveAndRename(t *testing.T) {
	root := gitRepo(t, map[string]string{"manual.pdf": buildValidTestPDF("Manual Revtrail")})
	h := newHarness(t, root)
	d := h.open("manual.pdf")
	h.frame()

	// Save a highlight annotation and ensure rename migrates it.
	if err := annotations.Save(d.path, []annotations.Entry{{
		ID: "h1", Kind: annotations.KindPDF, Color: annotations.Yellow, Quote: "Manual Revtrail",
		Page: 0, Rects: []annotations.Rect{{X: 0.1, Y: 0.1, W: 0.3, H: 0.04}}, Note: "Important",
		CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}}); err != nil {
		t.Fatal(err)
	}

	first := h.a.focus
	h.a.splitActive(sideRight)
	h.frame()
	second := h.a.focus
	if first == second {
		t.Fatal("expected a second editor group after split")
	}
	if first.pdfViews[d.path] == nil || second.pdfViews[d.path] == nil {
		t.Fatal("expected both split groups to have their own pdfView")
	}
	if first.pdfViews[d.path] == second.pdfViews[d.path] {
		t.Fatal("split groups should not share one pdfView instance")
	}
	if runtime.GOOS == "darwin" && second.pdfViews[d.path].native != nil {
		if got := len(second.pdfViews[d.path].native.Annotations()); got != 1 {
			t.Fatalf("expected split PDF reader to load 1 saved annotation, got %d", got)
		}
	}

	// Updating the PDF on disk refreshes its stamp on reload.
	oldStamp := d.stamp
	if err := os.WriteFile(d.path, []byte(buildValidTestPDF("Updated Revtrail")), 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(d.path, future, future)
	h.a.reloadDoc(d)
	h.settle(func() bool { return !d.loading })
	if d.stamp == oldStamp {
		t.Fatal("expected PDF reload to update file stamp")
	}
	if !d.pdf {
		t.Fatal("updated PDF should remain a PDF")
	}

	// Closing the second group's tab keeps the first group's pdfView intact.
	h.a.closeTab(second, d.path)
	h.frame()
	if first.pdfViews[d.path] == nil {
		t.Fatal("closing tab in second group removed first group's pdfView")
	}

	// Moving the tab to a new group transfers its pdfView without leaking.
	pvBeforeMove := first.pdfViews[d.path]
	other := h.a.splitBeside(first, sideRight)
	h.a.moveTab(first, d.path, other, sideNone, 0)
	if first.pdfViews[d.path] != nil {
		t.Fatal("source group retained pdfView after move")
	}
	if other.pdfViews[d.path] != pvBeforeMove {
		t.Fatal("target group did not receive moved pdfView")
	}

	// Renaming migrates annotations and reloads the new file type.
	if err := os.WriteFile(d.path, []byte("plain text now\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	txtPath := filepath.Join(filepath.Dir(d.path), "manual.txt")
	if err := os.Rename(d.path, txtPath); err != nil {
		t.Fatal(err)
	}
	h.a.renamed(d.path, txtPath)
	h.settle(func() bool { return !d.loading })
	h.frame()
	if d.pdf {
		t.Fatal("renamed non-PDF file should no longer be marked as PDF")
	}
	if other.pdfViews[d.path] != nil {
		t.Fatal("rename left stale pdfView")
	}
	if d.buf == nil {
		t.Fatal("renamed text file should load a text buffer")
	}
	migrated, err := annotations.Load(txtPath)
	if err != nil || len(migrated) != 1 || migrated[0].Note != "Important" {
		t.Fatalf("expected annotations migrated on rename, got err=%v entries=%+v", err, migrated)
	}
}

func TestPDFNavigationHelpers(t *testing.T) {
	for _, tc := range []struct {
		url  string
		want bool
	}{
		{"https://example.com/paper", true},
		{"http://example.com", true},
		{"mailto:dev@example.com", true},
		{"file:///tmp/a.pdf", false},
		{"javascript:alert(1)", false},
		{"", false},
	} {
		if got := isExternalPDFURL(tc.url); got != tc.want {
			t.Errorf("isExternalPDFURL(%q) = %v, want %v", tc.url, got, tc.want)
		}
	}

	dir := t.TempDir()
	pdf := filepath.Join(dir, "doc.pdf")
	if err := os.WriteFile(pdf, []byte(minimalPDF), 0o644); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "other.pdf")
	if err := os.WriteFile(other, []byte(minimalPDF), 0o644); err != nil {
		t.Fatal(err)
	}
	sameURL := "file://" + filepath.ToSlash(pdf) + "#page=3"
	otherURL := "file://" + filepath.ToSlash(other)
	if !sameLocalFileURL(sameURL, pdf) {
		t.Errorf("sameLocalFileURL(%q, %q) = false, want true", sameURL, pdf)
	}
	if sameLocalFileURL(otherURL, pdf) {
		t.Errorf("sameLocalFileURL(%q, %q) = true, want false", otherURL, pdf)
	}
	if sameLocalFileURL("https://example.com/doc.pdf", pdf) {
		t.Error("external URL matched local file")
	}
}
