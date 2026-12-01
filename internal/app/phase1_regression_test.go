package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/config"
	"revtrail/internal/hexui"
	"revtrail/internal/lsp"
	"revtrail/internal/nav"
)

func TestFolderlessWindowContextSafe(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "sample.bin")
	aPath := filepath.Join(dir, "a.txt")
	bPath := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(bin, []byte{0x00, 0x01, 'H', 'I', 0x02}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(aPath, []byte("one\ntwo\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bPath, []byte("one\nthree\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	h := newHarness(t, "")
	h.a.openIn(h.a.focus, aPath, goTo{})
	h.settle(func() bool { d := h.a.docs[aPath]; return d != nil && !d.loading })

	// Bookmarks / Recent Locations preview loading must not panic when wsCtx has no folder.
	h.a.bookmarks = []nav.Entry{{Path: aPath, Line: 1}}
	h.a.showBookmarks()
	h.settle(func() bool {
		return h.a.choices != nil && len(h.a.choices.locs) == 1 && len(h.a.choices.locs[0].preview) > 0
	})

	// Compare Files in a folderless window must succeed without panicking.
	h.a.compareFiles(aPath, bPath)
	h.settle(func() bool { return strings.HasPrefix(h.a.focus.active, diffTabPrefix) })

	// Hex search in a folderless window must work both before and after closeWorkspace.
	h.a.openIn(h.a.focus, bin, goTo{})
	h.settle(func() bool { d := h.a.docs[bin]; return d != nil && !d.loading })
	d := h.a.docs[bin]
	s := &hexui.Control{Query: "HI"}
	list := &ui.ListState{}
	hexui.Find(d.path, d.size, s, list, h.a.hexHost(d, nil))
	h.settle(func() bool { return !s.Searching && s.Selected && s.Anchor == 2 && s.Cursor == 3 })

	h.a.closeWorkspace()
	if h.a.wsCtx == nil || h.a.wsCtx.Err() != nil {
		t.Fatalf("closeWorkspace left unusable wsCtx: %v", h.a.wsCtx)
	}
}

func TestDefinitionPreviewBoundsAndUnsavedSnapshot(t *testing.T) {
	root := writeTree(t, map[string]string{"main.go": "package main\nfunc a() {}\n"})
	p := filepath.Join(root, "main.go")

	// Out-of-range line numbers must not panic.
	if got := definitionPreview(target{path: p, pos: lsp.Position{Line: 999}}, root, root, nil); got != "" {
		t.Fatalf("out-of-range preview = %q, want empty", got)
	}
	if got := definitionPreview(target{path: p, pos: lsp.Position{Line: -1}}, root, root, nil); got != "" {
		t.Fatalf("negative-line preview = %q, want empty", got)
	}

	// Unsaved buffer lines beyond the on-disk line count are served from snapshot.
	buf := editor.NewBuffer("package main\nfunc a() {}\n\n// doc\nfunc newlyAdded() {}\n")
	snaps := map[string]editor.Snapshot{p: buf.Snapshot()}
	got := definitionPreview(target{path: p, pos: lsp.Position{Line: 4}}, root, root, snaps)
	if !strings.Contains(got, "// doc") || !strings.Contains(got, "func newlyAdded()") {
		t.Fatalf("snapshot preview = %q", got)
	}
}

func TestSaveDocAtomicPreservesSymlinkAndMode(t *testing.T) {
	dir := t.TempDir()
	realFile := filepath.Join(dir, "script.sh")
	linkFile := filepath.Join(dir, "link.sh")
	if err := os.WriteFile(realFile, []byte("#!/bin/sh\necho old\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realFile, linkFile); err != nil {
		t.Fatal(err)
	}
	h := newHarness(t, dir)
	d := h.open("link.sh")
	d.buf.Set("#!/bin/sh\necho new\n")
	if !h.a.saveDoc(d, false) {
		t.Fatalf("saveDoc failed: %s", h.a.notice)
	}
	fi, err := os.Lstat(linkFile)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("symlink was broken: err=%v mode=%v", err, fi.Mode())
	}
	realInfo, err := os.Stat(realFile)
	if err != nil || realInfo.Mode().Perm() != 0o755 {
		t.Fatalf("real file mode = %o, err = %v; want 0755", realInfo.Mode().Perm(), err)
	}
	data, err := os.ReadFile(realFile)
	if err != nil || string(data) != "#!/bin/sh\necho new\n" {
		t.Fatalf("saved data = %q, err = %v", data, err)
	}
}

func TestToggleDiffLayoutOverridesDiffLayoutConfig(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a\n"}))
	h.a.cfg.DiffLayout = "split"
	h.a.cfg.DiffUnified = false
	ds := &editor.DiffState{}
	h.a.focus.diffs = map[string]*gitDiffTab{diffTabPrefix + "x": {state: ds}}

	h.a.toggleDiffLayout()
	if h.a.cfg.DiffLayout != "unified" || !h.a.cfg.DiffUnified || ds.Layout != editor.DiffUnified {
		t.Fatalf("first toggle: layout=%q unified=%v state=%v", h.a.cfg.DiffLayout, h.a.cfg.DiffUnified, ds.Layout)
	}
	h.a.toggleDiffLayout()
	if h.a.cfg.DiffLayout != "split" || h.a.cfg.DiffUnified || ds.Layout != editor.DiffSplit {
		t.Fatalf("second toggle: layout=%q unified=%v state=%v", h.a.cfg.DiffLayout, h.a.cfg.DiffUnified, ds.Layout)
	}
}

func TestRestoreSessionWithoutLayoutRestoresWorkspacePrefs(t *testing.T) {
	root := writeTree(t, map[string]string{"a.txt": "a\n"})
	cfg := config.Load(filepath.Join(t.TempDir(), "config.json"))
	cfg.Workspaces = map[string]config.Workspace{
		root: {
			SidebarHidden:   true,
			Navigator:       navGit,
			FindDirectories: []string{root},
			GitFavorites:    map[string]bool{"refs/heads/main": true},
		},
	}
	a := newApp(cfg)
	a.openWorkspace(root)
	if !a.sidebarOff || a.navigator != navGit || len(a.find.recentDirs) != 1 || !a.git.favorites["refs/heads/main"] {
		t.Fatalf("workspace prefs lost when Layout == nil: sidebarOff=%v nav=%d dirs=%v fav=%v",
			a.sidebarOff, a.navigator, a.find.recentDirs, a.git.favorites)
	}
}

func TestHasModalOpenBlocksGlobalShortcuts(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a\n"}))
	if h.a.hasModalOpen() {
		t.Fatal("fresh app reported modal open")
	}
	h.a.git.stashes.open = true
	if !h.a.hasModalOpen() {
		t.Fatal("stashes modal not reported by hasModalOpen")
	}
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyP)
	h.tt.Frame()
	if h.a.quick.open {
		t.Fatal("Cmd+Shift+P opened palette behind stashes modal")
	}
}
