package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/lsp"
	"revtrail/internal/uri"
	"revtrail/locales"
)

func newUsagesHarness(t *testing.T) (*harness, string) {
	h, f := newReadingHarness(t, map[string]string{
		"a.go":     "package a\n\nfunc Run() {}\n",
		"sub/b.go": "package sub\n\nfunc b() { a.Run(); a.Run() }\n",
	})
	b := filepath.Join(h.a.root, "sub", "b.go")
	f.refs = []lsp.Location{{URI: uri.FromPath(b), Range: span(2, 13, 16)}, {URI: uri.FromPath(b), Range: span(2, 22, 25)}}
	h.open("a.go")
	h.caretAt(2, 6)
	return h, b
}

// Show Usages lists the usages at the caret in a popup as wide as they
// want, each with its file, folder, line and code; the keys choose one,
// and a click outside it closes it.
func TestShowUsagesPopup(t *testing.T) {
	h, b := newUsagesHarness(t)
	h.press("Show Usages")
	h.settle(func() bool { return h.a.choices != nil && h.a.choices.buffers != nil })
	h.frame()
	ch := h.a.choices
	if ch.symbol != "Run" || len(ch.locs) != 2 {
		t.Fatalf("usages of %q: %d", ch.symbol, len(ch.locs))
	}
	popup, ok := h.tt.Find("Run" + locales.MsgIn() + "a.go")
	if !ok {
		t.Fatalf("no popup: %q", h.tt.Texts())
	}
	if popup.W >= harnessWidth/2 {
		t.Fatalf("the popup is %v wide in a window %v wide", popup.W, harnessWidth)
	}
	if !h.tt.HasText("2 references") || !h.tt.HasText("b.go") || !h.tt.HasText("sub") {
		t.Fatalf("rows: %q", h.tt.Texts())
	}
	if pre, hit, post := usageSnippet(ch.locs[1], ch.enc); pre+hit+post != "func b() { a.Run(); a.Run() }" || hit != "Run" {
		t.Fatalf("code %q %q %q", pre, hit, post)
	}

	// Outside it, a click closes it and leaves the editor where it was.
	h.tt.ClickAt(ui.Point{X: harnessWidth - 20, Y: harnessHeight - 60})
	h.frame()
	if h.a.choices != nil || h.a.activePath() != filepath.Join(h.a.root, "a.go") {
		t.Fatalf("a click outside left the popup open (%v) in %s", h.a.choices != nil, h.a.activePath())
	}

	h.press("Show Usages")
	h.settle(func() bool { return h.a.choices != nil })
	h.tt.Key(0, ui.KeyDown)
	h.tt.Key(0, ui.KeyEnter)
	h.settle(func() bool { return h.a.activePath() == b && h.a.activeEditor() != nil })
	if h.a.choices != nil || h.a.activeEditor().CursorPos() != (editor.Pos{Line: 2, Col: 22}) {
		t.Fatalf("Enter on the second usage went to %+v", h.a.activeEditor().CursorPos())
	}

	h.open("a.go")
	h.caretAt(2, 6)
	h.press("Show Usages")
	h.settle(func() bool { return h.a.choices != nil })
	h.tt.Key(0, ui.KeyEscape)
	h.frame()
	if h.a.choices != nil {
		t.Fatal("Escape left the popup open")
	}
}

// Find Usages shows the usages in the Find tool window at the bottom:
// a file's lines under it, the one clicked in the preview beside them,
// the one double-clicked opened.
func TestFindUsagesToolWindow(t *testing.T) {
	h, b := newUsagesHarness(t)
	h.press("Find Usages")
	h.settle(func() bool { return h.a.usages != nil && h.a.usages.previewEditor != nil })
	h.frame()
	if h.a.choices != nil || !h.a.term.usages {
		t.Fatalf("Find Usages showed a popup (%v), its window %v", h.a.choices != nil, h.a.term.usages)
	}
	if !h.tt.HasText(locales.UsagesTab("Run")) || !h.tt.HasText(locales.UsagesResults(2)) {
		t.Fatalf("no Find tool window: %q", h.tt.Texts())
	}
	if err := h.tt.Click("sub/b.go:3"); err != nil {
		t.Fatal(err)
	}
	h.frame()
	ch := h.a.usages
	if ch.selected != 0 || ch.previewEditor.CursorPos() != (editor.Pos{Line: 2, Col: 13}) {
		t.Fatalf("selected %d, preview at %+v", ch.selected, ch.previewEditor.CursorPos())
	}
	r, _ := h.tt.Find("sub/b.go:3")
	h.tt.ClickCount(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 2)
	h.settle(func() bool { return h.a.activePath() == b })
	if h.a.usages == nil {
		t.Fatalf("a double click opened %s, the results kept: %v", h.a.activePath(), h.a.usages != nil)
	}

	// Its stripe button hides it and shows it again; the terminal takes
	// its place at the bottom.
	if err := h.tt.Click(locales.UsagesFindWindow()); err != nil {
		t.Fatal(err)
	}
	h.frame()
	if h.a.term.usages {
		t.Fatal("the stripe button left the Find tool window shown")
	}
	h.a.showUsagesWindow(h.a.usages)
	h.a.openTerminalWindow(panelOutput)
	h.frame()
	if h.a.term.usages {
		t.Fatal("the Terminal did not take the Find tool window's place")
	}
}

// A row shows its file whole, so the pointer on it brings up no tooltip;
// a button drawn as an icon alone still names itself.
func TestUsagesRowsHaveNoRedundantTooltip(t *testing.T) {
	h, b := newUsagesHarness(t)
	h.press("Find Usages")
	h.settle(func() bool { return h.a.usages != nil && h.a.usages.previewEditor != nil })
	h.frame()
	tips := func() int { return strings.Count(strings.Join(h.tt.Texts(), "\x00"), b) }
	before := tips()
	if err := h.tt.Hover("b.go"); err != nil {
		t.Fatal(err)
	}
	h.tt.Advance(3 * time.Second)
	h.frame()
	if n := tips(); n != before {
		t.Fatalf("hovering the file row showed its path in a tooltip: %q", h.tt.Texts())
	}
	hide := func() int { return strings.Count(strings.Join(h.tt.Texts(), "\x00"), locales.UsagesHide()) }
	before = hide()
	r, _ := h.tt.Find(locales.UsagesHide())
	h.tt.MoveTo(r.Center())
	h.tt.Advance(3 * time.Second)
	h.frame()
	if hide() <= before {
		t.Fatalf("the Hide button gave no tooltip: %q", h.tt.Texts())
	}
}
