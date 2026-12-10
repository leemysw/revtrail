package app

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/egoist/mygo/ui"

	"revtrail/internal/search"
)

// Find in Files previews the chosen result's file as IntelliJ's: the
// whole file, read-only, at the matching line, which follows the
// choice; the rows show the file's name and line.
func TestFindInFilesPreviewsTheFile(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{
		"a.txt":     "one\ntwo needle\nthree\n",
		"sub/b.txt": "needle first\nsecond\n",
	}))
	h.a.find.opts.Query = "needle"
	h.a.openFindPopup()
	f := &h.a.find
	h.settle(func() bool { return f.err != nil || !f.running && len(f.results) == 2 })
	if f.err == search.ErrNoRipgrep {
		t.Skip("ripgrep is not installed")
	}
	if f.err != nil {
		t.Fatal(f.err)
	}
	f.row = 0
	h.frame()
	h.settle(func() bool { return f.preview.ed != nil && f.preview.path == f.results[0].path })
	first := f.results[0]
	if ed := f.preview.ed; !ed.ReadOnly || ed.CursorPos().Line != first.matches[0].Line || len(ed.TextBackgrounds) != 1 {
		t.Fatalf("preview of %s at line %d, %d marks", f.preview.path, ed.CursorPos().Line, len(ed.TextBackgrounds))
	}
	if !h.tt.HasText(filepath.Base(first.path) + " " + strconv.Itoa(first.matches[0].Line+1)) {
		t.Fatalf("the row shows no name and line: %q", h.tt.Texts())
	}
	h.tt.Key(0, ui.KeyDown)
	h.frame()
	second := f.results[1]
	h.settle(func() bool { return f.preview.ed != nil && f.preview.path == second.path })
	h.frame()
	if line := f.preview.ed.CursorPos().Line; line != second.matches[0].Line || f.preview.ed.Buffer.LineCount() < 3 {
		t.Fatalf("Down: preview of %s at line %d", f.preview.path, line)
	}
}

// The preview follows the appearance, as the editors do.
func TestFindInFilesPreviewFollowsTheAppearance(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "needle\n"}))
	h.a.find.opts.Query = "needle"
	h.a.openFindPopup()
	f := &h.a.find
	h.settle(func() bool { return f.err != nil || !f.running && len(f.results) == 1 })
	if f.err == search.ErrNoRipgrep {
		t.Skip("ripgrep is not installed")
	}
	f.row = 0
	h.frame()
	h.settle(func() bool { return f.preview.ed != nil })
	light := f.preview.ed.Theme
	h.tt.SetDark(true)
	h.frame()
	if f.preview.ed.Theme == light || f.preview.ed.Theme != h.a.edTheme {
		t.Fatal("the preview kept the light theme")
	}
}
