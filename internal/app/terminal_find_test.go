package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"revtrail/locales"
)

// Cmd+F in the terminal (Ctrl+F off macOS) opens a find bar, as
// IntelliJ's terminal: what is typed highlights its matches in the
// output and counts them, Enter steps through them, and Escape closes the
// bar, ends the search and gives the terminal the keyboard back.
func TestTerminalFind(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a"}))
	h.a.showTerminal()
	h.settle(func() bool {
		h.frame()
		return h.a.term.loadErr != nil || h.a.term.current() != nil
	})
	if err := h.a.term.loadErr; err != nil {
		t.Skip("no terminal library:", err)
	}
	p := h.a.term.current().pane
	p.term.Feed([]byte("\r\nneedle one\r\nhay\r\nneedle two\r\n"))
	h.frame()
	h.tt.Key(ui.Cmd, ui.KeyF)
	h.frame()
	if !p.find.open {
		t.Fatal("Cmd+F did not open the find bar")
	}
	if _, ok := h.tt.Find(locales.TerminalFindClose()); !ok {
		t.Fatal("no find bar")
	}
	h.tt.Type("NEEDLE")
	h.settle(func() bool { h.frame(); return p.find.status.Total == 2 && p.find.status.Selected == 1 })
	if !h.tt.HasText("1/2") {
		t.Fatalf("no count: %q", h.tt.Texts())
	}
	h.tt.Key(0, ui.KeyEnter)
	h.settle(func() bool { h.frame(); return p.find.status.Selected == 2 })

	h.tt.Key(0, ui.KeyEscape)
	h.frame()
	h.frame()
	if p.find.open || p.term.SearchStatus().Text != "" {
		t.Fatalf("Escape left the find open (%v) or the search going (%+v)", p.find.open, p.term.SearchStatus())
	}
	if h.a.term.focus != p {
		t.Fatal("the terminal did not get the keyboard back")
	}
}
