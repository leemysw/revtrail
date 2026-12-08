package app

import (
	"testing"

	"revtrail/locales"
)

// The Terminal tool window moves to the right from its stripe button's
// menu, as IntelliJ's: there it shows beside the editors with the Git
// tool window under both, and moved back to the bottom it takes the Git
// tool window's place.
func TestMoveTerminalToTheRight(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a"}))
	h.open("a.txt")
	moveTo := func(side string) {
		t.Helper()
		if err := h.tt.RightClick("Show Terminal"); err != nil {
			t.Fatal(err)
		}
		if err := h.tt.ChooseMenuItem(locales.ToolMoveTo(), side); err != nil {
			t.Fatal(err)
		}
		h.tt.Frame()
	}
	if b, ok := h.tt.Find("Show Terminal"); !ok || b.X > harnessWidth/2 {
		t.Fatalf("the Terminal's button is not on the left stripe: %+v", b)
	}

	moveTo(locales.ToolSideRight())
	if b, ok := h.tt.Find("Show Terminal"); !h.a.cfg.TerminalRight || !ok || b.X < harnessWidth-40 {
		t.Fatalf("the Terminal's button is not on the right stripe: %+v", b)
	}
	// Tasks show in the Terminal tool window without starting a shell.
	if err := h.tt.Click(locales.ToolMore()); err != nil {
		t.Fatal(err)
	}
	if err := h.tt.ChooseMenuItem(locales.TasksTitle()); err != nil {
		t.Fatal(err)
	}
	if err := h.tt.Click(locales.ToolGitLog()); err != nil {
		t.Fatal(err)
	}
	h.tt.Frame()
	term, termShown := h.tt.Find(locales.TermHide())
	git, gitShown := h.tt.Find(locales.GitWindowHide())
	if !termShown || !gitShown {
		t.Fatalf("terminal shown %v, Git shown %v", termShown, gitShown)
	}
	if term.X < harnessWidth/2 || git.Y <= term.Y {
		t.Fatalf("the Terminal at %+v is not on the right above the Git tool window at %+v", term, git)
	}
	editor, ok := h.tt.Find("a.txt")
	if !ok || editor.X >= term.X {
		t.Fatalf("the editors at %+v are not left of the Terminal at %+v", editor, term)
	}

	moveTo(locales.ToolSideBottom())
	if h.a.cfg.TerminalRight || !h.a.term.open || h.a.term.log {
		t.Fatalf("moved back: right %v, terminal %v, Git %v", h.a.cfg.TerminalRight, h.a.term.open, h.a.term.log)
	}
	if _, ok := h.tt.Find(locales.GitWindowHide()); ok {
		t.Fatal("the Git tool window still shows beside the Terminal at the bottom")
	}
	if b, ok := h.tt.Find("Show Terminal"); !ok || b.X > harnessWidth/2 {
		t.Fatalf("the Terminal's button did not come back to the left stripe: %+v", b)
	}
}
