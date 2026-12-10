package app

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"revtrail/locales"
)

func recentShown(h *harness) []string {
	var out []string
	for _, f := range h.a.recentPop.files {
		out = append(out, f.Path)
	}
	return out
}

// Cmd+E lists the files shown lately, the latest first, with the one
// before chosen; Cmd+E again shows only those edited, as IntelliJ's
// Show edited only; Backspace forgets a file, and Enter opens one.
func TestRecentFilesPopup(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n", "c.txt": "c\n"}))
	a := h.open("a.txt")
	h.caretAt(0, 0)
	h.tt.Type("x")
	h.frame()
	h.open("b.txt")
	h.open("c.txt")
	h.a.closeTab(h.a.focus, a.path)
	h.frame()

	h.tt.Key(ui.Cmd, ui.KeyE)
	h.frame()
	r := &h.a.recentPop
	if !r.open || !slices.Equal(recentShown(h), []string{"c.txt", "b.txt", "a.txt"}) || r.col != recentFiles || r.sel[recentFiles] != 1 {
		t.Fatalf("Recent Files: open %v %v column %d sel %v", r.open, recentShown(h), r.col, r.sel)
	}
	if !h.tt.HasText(locales.RecentFilesTitle()) || !h.tt.HasText(locales.NavigatorProject()) {
		t.Fatal("Recent Files shows no title or tool windows")
	}
	if f := h.a.recentFooter(); !strings.HasSuffix(f, filepath.Join(filepath.Base(h.a.root), "b.txt")) {
		t.Fatalf("footer %q, want the path of b.txt", f)
	}

	h.tt.Key(ui.Cmd, ui.KeyE)
	h.frame()
	if !r.edited || !slices.Equal(recentShown(h), []string{"a.txt"}) || !h.tt.HasText(locales.RecentEditedFiles()) {
		t.Fatalf("Show edited only: %v %v", r.edited, recentShown(h))
	}
	h.tt.Key(ui.Cmd, ui.KeyE)
	h.frame()
	if r.edited || len(r.files) != 3 {
		t.Fatalf("Cmd+E again: edited %v %v", r.edited, recentShown(h))
	}

	h.tt.Key(0, ui.KeyBackspace)
	h.frame()
	if slices.Contains(recentShown(h), "b.txt") || slices.Contains(h.a.recent, filepath.Join(h.a.root, "b.txt")) {
		t.Fatalf("Backspace kept b.txt: %v", recentShown(h))
	}

	h.tt.Type("a")
	h.frame()
	if !slices.Equal(recentShown(h), []string{"a.txt"}) {
		t.Fatalf("speed search for a: %v", recentShown(h))
	}
	h.tt.Key(0, ui.KeyEnter)
	h.settle(func() bool { d := h.a.docs[a.path]; return d != nil && !d.loading })
	if r.open || h.a.focus.active != a.path || h.a.focus.preview != "" {
		t.Fatalf("Enter: open %v active %q preview %q", r.open, h.a.focus.active, h.a.focus.preview)
	}
}

// Left gives the keyboard to the tool windows, and a speed search that
// matches only a tool window chooses it: Enter shows it.
func TestRecentFilesShowsAToolWindow(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a\n"}))
	h.open("a.txt")
	h.tt.Key(ui.Cmd, ui.KeyE)
	h.frame()
	r := &h.a.recentPop
	h.tt.Key(0, ui.KeyLeft)
	h.frame()
	if r.col != recentTools || r.sel[recentTools] != 0 || h.a.recentFooter() != "" {
		t.Fatalf("Left: column %d sel %v footer %q", r.col, r.sel, h.a.recentFooter())
	}
	h.tt.Type("problems")
	h.frame()
	if r.col != recentTools || len(r.tools) != 1 || len(r.files) != 0 {
		t.Fatalf("speed search for problems: column %d tools %v files %v", r.col, r.tools, r.files)
	}
	h.tt.Key(0, ui.KeyEnter)
	h.frame()
	if r.open || h.a.sidebarOff || h.a.navigator != navProblems {
		t.Fatalf("Enter: open %v sidebar off %v navigator %d", r.open, h.a.sidebarOff, h.a.navigator)
	}
}
