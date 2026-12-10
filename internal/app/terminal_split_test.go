package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"revtrail/locales"
)

// The Terminal splits as IntelliJ's: Cmd+D opens a terminal in a group
// of its own right of the current one, each group with its tab bar; a
// tab dragged onto another group's middle or tab bar joins it, and one
// dragged to a group's edge makes a group of its own there; a group goes
// with its last tab.
func TestTerminalSplitGroups(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a"}))
	h.a.showTerminal()
	h.settle(func() bool {
		h.frame()
		return h.a.term.loadErr != nil || h.a.term.current() != nil
	})
	if err := h.a.term.loadErr; err != nil {
		t.Skip("no terminal library:", err)
	}
	tp := &h.a.term
	first := tp.current()
	view := func(tab *termTab) ui.Rect {
		t.Helper()
		for _, n := range h.tt.AccessAll() {
			if n.Name == locales.MsgTerminal()+tab.name && n.Bounds.W > 0 {
				return n.Bounds
			}
		}
		t.Fatalf("no terminal of %q shown", tab.name)
		return ui.Rect{}
	}

	h.tt.Key(ui.Cmd, ui.KeyD)
	h.frame()
	h.frame()
	second := tp.current()
	if second == first || second.name != "Local (2)" || tp.focus != second.pane {
		t.Fatalf("Cmd+D did not open a second terminal with the keyboard: %+v", second)
	}
	gs := tp.groups()
	if len(gs) != 2 || tp.layout.below || gs[0].tabs[0] != first || gs[1].tabs[0] != second {
		t.Fatalf("not two groups side by side: %s", tp.layout.shape())
	}
	l, r := view(first), view(second)
	if r.X < l.X+l.W-1 || l.Y != r.Y || l.W < 50 || r.W < 50 {
		t.Fatalf("not side by side: %+v %+v", l, r)
	}
	if _, ok := h.tt.Find("Local"); !ok {
		t.Fatalf("no tab bar of the left group: %q", h.tt.Texts())
	}
	if _, ok := h.tt.Find("Local (2)"); !ok {
		t.Fatalf("no tab bar of the right group: %q", h.tt.Texts())
	}

	drag := func(from, to ui.Point) {
		h.tt.Press(from, 0)
		h.frame()
		for i := 1; i <= 6; i++ {
			h.tt.MoveTo(ui.Point{X: from.X + (to.X-from.X)*float32(i)/6, Y: from.Y + (to.Y-from.Y)*float32(i)/6})
			h.frame()
		}
		h.tt.Release(to)
		h.frame()
		h.frame()
	}
	tabAt := func(name string) ui.Point {
		r, ok := h.tt.Find(name)
		if !ok {
			t.Fatalf("no tab %q", name)
		}
		return r.Center()
	}

	// Onto the left group's middle: it joins it, and the right group goes.
	l = view(first)
	drag(tabAt("Local (2)"), l.Center())
	if gs := tp.groups(); len(gs) != 1 || len(gs[0].tabs) != 2 || gs[0].active != second {
		t.Fatalf("the tab did not join the group: %s %d", tp.layout.shape(), len(tp.groups()[0].tabs))
	}

	// To the group's bottom edge: a group of its own under it.
	l = view(second)
	drag(tabAt("Local (2)"), ui.Point{X: l.X + l.W/2, Y: l.Y + l.H - 4})
	if gs := tp.groups(); len(gs) != 2 || !tp.layout.below || gs[1].tabs[0] != second {
		t.Fatalf("the tab did not go under the group: %s", tp.layout.shape())
	}

	h.a.closeTermTab(second)
	h.frame()
	if gs := tp.groups(); len(gs) != 1 || tp.layout.group == nil || tp.current() != first {
		t.Fatalf("closing the tab left %s", tp.layout.shape())
	}
}
