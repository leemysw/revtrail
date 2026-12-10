package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/search"
)

// Search Everywhere opens on All: the recent files until something is
// typed, then the files and the actions that match; Tab moves on to the
// next tab.
func TestSearchEverywhere(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"recent.txt": "a", "notes.txt": "b"}))
	h.open("notes.txt")
	h.a.ensureFiles()
	h.settle(func() bool { return h.a.quick.files != nil })
	h.a.searchEverywhere()
	h.frame()
	q := &h.a.quick
	if !q.open || !q.all || len(q.results) != 1 || q.results[0].Path != "notes.txt" {
		t.Fatalf("All shows %v, want the recent file", q.results)
	}
	h.tt.Type("notes")
	h.frame()
	if q.allFiles != 1 || q.results[0].Path != "notes.txt" {
		t.Fatalf("All for notes: %d files of %v", q.allFiles, q.results)
	}
	q.query = "recent files"
	h.frame()
	i := slices.IndexFunc(q.results, func(r search.Scored) bool { return r.Path == commandLabel("Recent Files") })
	if i < q.allFiles || !q.quickAction(i) {
		t.Fatalf("All for recent files: action at %d of %v, files %d", i, q.results, q.allFiles)
	}
	h.a.chooseQuick(i)
	h.frame()
	if q.open || !h.a.recentPop.open {
		t.Fatalf("choosing Recent Files: Search Everywhere %v, Recent Files %v", q.open, h.a.recentPop.open)
	}
	h.tt.Key(0, ui.KeyEscape)
	h.frame()

	h.a.searchEverywhere()
	q.query = "x"
	h.frame()
	for _, want := range []string{"x", "#x", ">x"} {
		h.tt.Key(0, ui.KeyTab)
		h.frame()
		if q.query != want || q.all {
			t.Fatalf("Tab: query %q all %v, want %q", q.query, q.all, want)
		}
	}
	h.tt.Key(ui.Shift, ui.KeyTab)
	h.tt.Key(ui.Shift, ui.KeyTab)
	h.tt.Key(ui.Shift, ui.KeyTab)
	h.frame()
	if q.query != "x" || !q.all {
		t.Fatalf("Shift+Tab back to All: query %q all %v", q.query, q.all)
	}
}

// The View, Navigate and Git menus' items, in their submenus too, run
// commands that exist.
func TestMenuBarCommands(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a"}))
	names := map[string]bool{}
	for _, cmd := range commands() {
		names[cmd.name] = true
	}
	run := func(fn func()) { fn() }
	var check func(menu string, items []*mygo.MenuItem)
	check = func(menu string, items []*mygo.MenuItem) {
		for _, it := range items {
			if it.Submenu != nil {
				check(menu+" › "+it.Label, it.Submenu)
			}
			if it.Click != nil && it.Type != mygo.MenuItemRadio && !names[it.ID] {
				t.Errorf("%s: %q runs no command (%q)", menu, it.Label, it.ID)
			}
		}
	}
	for _, m := range []*mygo.MenuItem{h.a.viewMenu(run), h.a.navigateMenu(run), h.a.codeMenu(run), h.a.refactorMenu(run), h.a.gitMenu(run)} {
		check(m.Label, m.Submenu)
	}
}
