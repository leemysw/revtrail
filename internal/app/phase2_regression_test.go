package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"revtrail/internal/config"
	"revtrail/internal/git"
	"revtrail/internal/lsp"
	"revtrail/internal/nav"
)

func TestNotificationsHonorSettings(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "hello\n"}))
	type sent struct {
		kind                 notifyKind
		title, body          string
		sound, badge, bounce bool
	}
	var got []sent
	h.a.notifySend = func(kind notifyKind, title, body string, sound, badge, bounce bool) {
		got = append(got, sent{kind, title, body, sound, badge, bounce})
	}

	// All switches off by default: nothing fires.
	h.a.notifyEvent(notifyWaiting, "term", "waiting")
	h.a.notifyEvent(notifyDone, "build", "ok")
	h.a.notifyEvent(notifyFailed, "test", "fail")
	if len(got) != 0 {
		t.Fatalf("unexpected notifications while disabled: %+v", got)
	}

	h.a.cfg.NotifyWaiting = true
	h.a.cfg.NotifyDone = true
	h.a.cfg.NotifyFailed = true
	h.a.cfg.NotifySound = true
	h.a.cfg.DockBadge = true
	h.a.cfg.BounceDock = true

	h.a.notifyEvent(notifyWaiting, "zsh", "needs input")
	h.a.notifyEvent(notifyDone, "go build", "ok")
	h.a.notifyEvent(notifyFailed, "go test", "err")
	if len(got) != 3 {
		t.Fatalf("got %d notifications, want 3", len(got))
	}
	if got[0].kind != notifyWaiting || !got[0].sound || !got[0].badge || !got[0].bounce {
		t.Fatalf("unexpected first notification: %+v", got[0])
	}
	if got[1].kind != notifyDone || got[2].kind != notifyFailed {
		t.Fatalf("unexpected done/failed notifications: %+v", got[1:])
	}
}

func TestTerminalScrollMultiplierFromConfig(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a\n"}))
	h.a.cfg.TermScrollPrecision = 1.75
	h.a.cfg.TermScrollDiscrete = 6
	m := h.a.terminalScrollMultiplier()
	if m.Precision != 1.75 || m.Discrete != 6 {
		t.Fatalf("scroll multiplier = %+v, want {1.75 6}", m)
	}
}

func TestRenamedMigratesBookmarksAndRecentPlaces(t *testing.T) {
	root := writeTree(t, map[string]string{"old.go": "package p\n"})
	h := newHarness(t, root)
	oldPath := filepath.Join(root, "old.go")
	newPath := filepath.Join(root, "new.go")
	h.open("old.go")
	h.a.bookmarks = []nav.Entry{{Path: oldPath, Line: 0}}
	h.a.visited.Add(nav.Entry{Path: oldPath, Line: 0})
	h.a.edits.Add(nav.Entry{Path: oldPath, Line: 0})
	h.a.recent = []string{oldPath}

	if err := os.Rename(oldPath, newPath); err != nil {
		t.Fatal(err)
	}
	h.a.renamed(oldPath, newPath)

	if h.a.bookmarks[0].Path != newPath {
		t.Fatalf("bookmark path = %q, want %q", h.a.bookmarks[0].Path, newPath)
	}
	if h.a.visited.List[0].Path != newPath || h.a.edits.List[0].Path != newPath {
		t.Fatalf("visited/edits not migrated: %+v %+v", h.a.visited.List, h.a.edits.List)
	}
	if h.a.recent[0] != newPath {
		t.Fatalf("recent path = %q, want %q", h.a.recent[0], newPath)
	}
}

func TestGoToLineClampsAndCountsRunes(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"utf8.txt": "你好世界abc\n第二行\n"}))
	d := h.open("utf8.txt")
	st := h.a.focus.eds[d.path]
	h.a.quick = quickOpen{open: true, query: ":1:3", line: 1, col: 3}
	h.a.chooseQuick(0)
	if pos := st.CursorPos(); pos.Line != 0 || pos.Col != len("你好") {
		t.Fatalf("rune col 3 -> pos %+v, want line 0 byte col %d", pos, len("你好"))
	}
	// Line beyond EOF must clamp safely without panicking.
	h.a.quick = quickOpen{open: true, query: ":9999", line: 9999, col: 0}
	h.a.chooseQuick(0)
	if pos := st.CursorPos(); pos.Line != d.buf.LineCount()-1 {
		t.Fatalf("clamped line = %d, want %d", pos.Line, d.buf.LineCount()-1)
	}
}

func TestEditorEditsPreservesCRLF(t *testing.T) {
	text := "hello\r\nworld\r\n"
	edits, err := editorEdits(text, []lsp.TextEdit{{
		Range:   lsp.Range{Start: lsp.Position{Line: 0, Character: 0}, End: lsp.Position{Line: 0, Character: 5}},
		NewText: "HELLO",
	}}, lsp.UTF16)
	if err != nil {
		t.Fatal(err)
	}
	got, err := applyEdits(text, edits)
	if err != nil {
		t.Fatal(err)
	}
	if got != "HELLO\r\nworld\r\n" {
		t.Fatalf("CRLF broken: %q", got)
	}
}

func TestSyncInclusionClearsStaleBlocksWhenIncludedEmpty(t *testing.T) {
	g := &gitState{
		blocks: map[string]git.BlockSelection{
			"/repo/gone.go": {Digest: "d", Mask: "10"},
		},
	}
	g.syncInclusion(nil)
	if len(g.blocks) != 0 {
		t.Fatalf("stale blocks retained: %+v", g.blocks)
	}
}

func TestMoveTabPreservesPinnedState(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a\n", "b.txt": "b\n"}))
	a := h.open("a.txt")
	h.open("b.txt")
	left := h.a.focus
	h.a.togglePin(left, a.path)
	if !left.pinned[a.path] {
		t.Fatal("failed to pin tab")
	}
	h.a.splitActive(sideRight)
	right := h.a.focus
	h.a.moveTab(left, a.path, right, 0, len(right.order))
	if left.pinned[a.path] {
		t.Fatal("source group still holds pinned flag")
	}
	if !right.pinned[a.path] {
		t.Fatal("destination group lost pinned flag")
	}
}

func TestDirStateEntryCacheAndHiddenNames(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"keep.go": "package p\n", ".DS_Store": "x", "hide.tmp": "y"}))
	h.a.cfg.HiddenNames = ".DS_Store"
	h.frame()
	d := h.a.dirs[h.a.root]
	if d == nil || len(d.byPath) == 0 {
		t.Fatal("dirState byPath cache not populated")
	}
	keep := filepath.Join(h.a.root, "keep.go")
	if _, ok := h.a.entry(keep); !ok {
		t.Fatal("entry lookup failed via byPath cache")
	}
	paths1 := h.a.entryPaths(d)
	if len(paths1) != 2 {
		t.Fatalf("initial visible paths = %v, want 2", paths1)
	}
	h.a.cfg.HiddenNames = ".DS_Store, hide.tmp"
	paths2 := h.a.entryPaths(d)
	if len(paths2) != 1 || filepath.Base(paths2[0]) != "keep.go" {
		t.Fatalf("updated visible paths = %v, want [keep.go]", paths2)
	}
}

// The project tree hides version control data and compiled leftovers by
// default, as IntelliJ's ignored files and folders, patterns included.
func TestTreeHidesVersionControlAndLeftoversByDefault(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{
		"main.py": "x\n", ".git/HEAD": "ref\n", ".hg/store": "x", ".svn/x": "x", "CVS/Root": "x",
		"__pycache__/main.cpython.pyc": "x", "lib.pyc": "x", "notes.txt~": "x", ".DS_Store": "x", ".github/ci.yml": "x",
	}))
	h.a.cfg.HiddenNames = config.DefaultHiddenNames
	h.frame()
	var shown []string
	for _, p := range h.a.entryPaths(h.a.dirs[h.a.root]) {
		shown = append(shown, filepath.Base(p))
	}
	if !slices.Equal(shown, []string{".github", "main.py"}) {
		t.Fatalf("the tree shows %q", shown)
	}
	h.a.cfg.HiddenNames = "*.py; .git"
	if shown := h.a.entryPaths(h.a.dirs[h.a.root]); slices.ContainsFunc(shown, func(p string) bool {
		return filepath.Base(p) == "main.py" || filepath.Base(p) == ".git"
	}) || len(shown) != 8 {
		t.Fatalf("with *.py; .git the tree shows %q", shown)
	}
}
