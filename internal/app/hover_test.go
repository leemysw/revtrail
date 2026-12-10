package app

import (
	"github.com/egoist/mygo/ui"
	"path/filepath"
	"testing"

	"revtrail/locales"
)

// goplsPackageHover is what gopls answers over a package clause whose doc
// comment ends in a "[Name]: text" line, which it escapes as \[.
const goplsPackageHover = "```go\npackage main\n```\n\n---\n\nRevtrail is a reader.\n\n\\[PROTOCOL]: update this header\n\n\n---\n\n - Package path: revtrail\n - Module: revtrail"

func TestSplitHoverReadsGoplsAsQuickDocumentation(t *testing.T) {
	d := splitHover(goplsPackageHover)
	if d.lang != "go" || d.definition != "package main" {
		t.Fatalf("definition %q %q", d.lang, d.definition)
	}
	if want := "Revtrail is a reader.\n\n\\[PROTOCOL]: update this header"; d.body != want {
		t.Fatalf("body %q, want %q", d.body, want)
	}
	if len(d.sections) != 2 || d.sections[0] != [2]string{"Package path", "revtrail"} || d.sections[1] != [2]string{"Module", "revtrail"} {
		t.Fatalf("sections %q", d.sections)
	}
	// Without a definition or sections, the whole answer is the text.
	if d := splitHover("Some *text*.\n\n- a list\n"); d.definition != "" || d.sections != nil || d.body != "Some *text*.\n\n- a list" {
		t.Fatalf("%+v", d)
	}
}

// A hover shows as IntelliJ's Quick Documentation: the declaration as
// code with no box, language or copy button, the text as text even where
// gopls escaped a bracket as \[ (no display math swallowing the rest), and
// gopls's "- Package path" items as a table, without rules.
func TestHoverShowsAsQuickDocumentation(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"main.go": "package main\n"}))
	d := h.open("main.go")
	g := h.a.focus
	st := g.eds[filepath.Join(h.a.root, "main.go")]
	if d == nil || st == nil {
		t.Fatal("main.go did not open")
	}
	h.a.showHover(st, false, hoverResult{start: 8, end: 12, markdown: goplsPackageHover})
	h.frame()
	h.frame()
	for _, want := range []string{"package main", "Revtrail is a reader.", "[PROTOCOL]: update this header", "Package path:", "Module:"} {
		if !h.tt.HasText(want) {
			t.Fatalf("no %q in the hover: %q", want, h.tt.Texts())
		}
	}
	if h.tt.HasText("---") || h.tt.HasText("- Package path") {
		t.Fatalf("rules or raw items show: %q", h.tt.Texts())
	}
	if _, ok := h.tt.Find("Code, go"); ok {
		t.Fatal("the declaration shows in a code block with its language")
	}
	if _, ok := h.tt.Find("Copy code"); ok {
		t.Fatal("the declaration has a copy button")
	}
}

// A change marker's popup is IntelliJ's: below the changed lines, a
// toolbar tab of icons (no file name, Copy text or close button) over the
// old lines, which line up with the editor's text; Show Diff opens the
// file's diff, and a press elsewhere closes it.
func TestGitChangePopupIsIntelliJs(t *testing.T) {
	root := gitRepo(t, map[string]string{"a.txt": "one\ntwo\nthree\nfour\n"})
	writeFile(t, root, "a.txt", "one\nTWO\nthree\nfour\n")
	h := newHarness(t, root)
	h.readGit()
	d := h.open("a.txt")
	h.settle(func() bool { return d.gitChanges != nil })
	if len(h.a.focus.changeBars) != 1 {
		t.Fatalf("change bars %v", h.a.focus.changeBars)
	}
	bar := h.a.focus.changeBars[0].r
	h.tt.ClickAt(ui.Point{X: bar.X + bar.W/2, Y: bar.Y + bar.H/2})
	h.frame()
	if h.a.git.peek == nil {
		t.Fatal("the marker did not open its popup")
	}
	for _, label := range []string{locales.CommandPreviousChange(), locales.CommandNextChange(), "Roll back change 1", locales.CommitShowDiff(), locales.GutterCopyOriginal(), locales.GutterShowDifferences()} {
		if _, ok := h.tt.Find(label); !ok {
			t.Fatalf("no %q in the popup", label)
		}
	}
	if _, ok := h.tt.Find("Close Change Preview"); ok {
		t.Fatal("the popup has a close button")
	}
	popup, ok := h.tt.Find(locales.MsgGitChangePreview())
	if !ok {
		t.Fatal("no popup")
	}
	if popup.Y < bar.Y+bar.H-1 {
		t.Fatalf("the popup at %v covers the changed line at %v", popup, bar)
	}
	if popup.X < bar.X+bar.W {
		t.Fatalf("the popup at %v starts left of the text, the marker at %v", popup, bar)
	}

	h.tt.ClickAt(ui.Point{X: popup.X + popup.W/2, Y: popup.Y + popup.H + 80})
	h.frame()
	if h.a.git.peek != nil {
		t.Fatal("a press elsewhere did not close the popup")
	}

	h.tt.ClickAt(ui.Point{X: bar.X + bar.W/2, Y: bar.Y + bar.H/2})
	h.frame()
	if err := h.tt.Click(locales.CommitShowDiff()); err != nil {
		t.Fatal(err)
	}
	if h.a.git.peek != nil {
		t.Fatal("Show Diff left the popup open")
	}
	h.settle(func() bool { return h.a.focus.diffs[h.a.focus.active] != nil })
}
