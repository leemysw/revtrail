package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// Cmd+I switches a Markdown, SVG or HTML file between its text and its
// preview, as Typora's source mode, and leaves other files alone.
func TestTogglePreviewKey(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.md": "# Title\n", "b.txt": "b"}))
	h.open("a.md")
	h.tt.Frame()
	g := h.a.focus
	for i, want := range []markdownMode{markdownRendered, markdownSource} {
		h.tt.Key(ui.Cmd, ui.KeyI)
		h.tt.Frame()
		if got := g.markdownModes[g.active]; got != want {
			t.Fatalf("press %d: mode %d, want %d", i+1, got, want)
		}
	}
	h.a.setMarkdownMode(g, markdownSideBySide)
	h.tt.Key(ui.Cmd, ui.KeyI)
	h.tt.Frame()
	if g.markdownModes[g.active] != markdownRendered {
		t.Fatal("Editor and Preview did not switch to the preview")
	}
	h.open("b.txt")
	h.tt.Key(ui.Cmd, ui.KeyI)
	h.tt.Frame()
	if _, ok := g.markdownModes[g.active]; ok {
		t.Fatal("a text file took a preview mode")
	}
}

// In the project view Cmd+C copies the chosen files, as Finder's Copy,
// and Alt+Cmd+C their paths, as Finder's Copy as Pathname.
func TestTreeCopyKeys(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a", "b.txt": "b"}))
	h.tt.Frame()
	if err := h.tt.Click("a.txt"); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	var copied []string
	h.host.copy = func(paths ...string) error { copied = paths; return nil }
	h.tt.Key(ui.Cmd, ui.KeyC)
	h.tt.Frame()
	a := h.a.treeChosen()
	if len(a) != 1 || !slices.Equal(copied, a) {
		t.Fatalf("Cmd+C copied %v, chosen %v", copied, a)
	}
	if isMac {
		// On macOS the Edit menu takes Cmd+C before the window does.
		copied = nil
		h.tt.Command("copy")
		h.tt.Frame()
		if !slices.Equal(copied, a) {
			t.Fatalf("the Edit menu's Copy copied %v", copied)
		}
	}
	h.tt.Key(ui.Alt|ui.Cmd, ui.KeyC)
	h.tt.Frame()
	if got := h.a.services.ReadClipboard(); got != a[0] {
		t.Fatalf("Alt+Cmd+C copied %q, want %q", got, a[0])
	}
}
