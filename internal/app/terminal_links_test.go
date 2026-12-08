package app

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/uri"
)

// A Cmd+click on a terminal's link opens in Revtrail what names a file
// or a folder of the project, as IntelliJ's terminal does: a path
// printed as text, a file hyperlink (ls --hyperlink, ripgrep, coding
// agents) or an editor's file URL (Codex's vscode://file/…), each at its
// line and column. Web pages and folders outside the project are left to
// the system.
func TestTerminalLinksOpenInRevtrail(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{
		"a.go":     "package a\n\nfunc A() {}\n\nfunc B() {}\n",
		"sub/b.go": "package sub\n",
	}))
	a := filepath.Join(h.a.root, "a.go")
	host, _ := os.Hostname()
	fileURL := uri.FromPath(a)
	hostURL := (&url.URL{Scheme: "file", Host: host, Path: filepath.ToSlash(a)}).String()
	editorURL := "vscode://file" + (&url.URL{Path: filepath.ToSlash(a)}).EscapedPath() + ":5:6"

	for _, tc := range []struct {
		link string
		want editor.Pos
	}{
		{fileURL, editor.Pos{}},
		{"a.go:3:6", editor.Pos{Line: 2, Col: 5}},
		{fileURL + "#L5", editor.Pos{Line: 4}},
		{fileURL + "#L3C6", editor.Pos{Line: 2, Col: 5}},
		{fileURL + ":5:6", editor.Pos{Line: 4, Col: 5}},
		{hostURL + "#L3", editor.Pos{Line: 2}},
		{editorURL, editor.Pos{Line: 4, Col: 5}},
	} {
		h.a.closeTabs(h.a.focus, "", closeAllTabs)
		if !h.a.openTermLink(&termPane{}, tc.link) {
			t.Fatalf("%s was left to the system", tc.link)
		}
		h.settle(func() bool {
			d := h.a.docs[a]
			return h.a.activePath() == a && d != nil && !d.loading && h.a.activeEditor() != nil
		})
		h.tt.Frame()
		if got := h.a.activeEditor().CursorPos(); got != tc.want {
			t.Fatalf("%s opened at %+v, want %+v", tc.link, got, tc.want)
		}
	}

	sub := filepath.Join(h.a.root, "sub")
	h.a.sidebarOff = true
	if !h.a.openTermLink(&termPane{}, uri.FromPath(sub)) || h.a.sidebarOff || h.a.reveal != sub {
		t.Fatalf("the project's folder was not chosen in the project view: shown %v, reveal %q", !h.a.sidebarOff, h.a.reveal)
	}

	for _, link := range []string{
		"https://example.com/a.go",
		"file://elsewhere.example/" + filepath.ToSlash(a),
		uri.FromPath(t.TempDir()),
		"missing.go:3",
	} {
		if h.a.openTermLink(&termPane{}, link) {
			t.Fatalf("%s opened in Revtrail", link)
		}
	}
}
