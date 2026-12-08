package app

import (
	"context"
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

// readingFake is a language server answering IntelliJ's Go To and
// caret cards.
type readingFake struct {
	*fakeClient
	impl, typ, refs []lsp.Location
	sig             *lsp.Signature
}

func (f *readingFake) References(context.Context, string, lsp.Position) ([]lsp.Location, error) {
	return f.refs, nil
}

func (f *readingFake) Implementation(context.Context, string, lsp.Position) ([]lsp.Location, error) {
	return f.impl, nil
}
func (f *readingFake) TypeDefinition(context.Context, string, lsp.Position) ([]lsp.Location, error) {
	return f.typ, nil
}
func (f *readingFake) SignatureHelp(context.Context, string, lsp.Position) (*lsp.Signature, error) {
	return f.sig, nil
}

func newReadingHarness(t *testing.T, files map[string]string) (*harness, *readingFake) {
	h := newHarness(t, writeTree(t, files))
	h.a.cfg.Trust(h.a.root)
	f := &readingFake{fakeClient: h.fc}
	h.a.langs[langGo].server = serverOf(h.a.root, f)
	t.Cleanup(func() { h.a.langs[langGo].server.StopWait(time.Second) })
	return h, f
}

// press presses the key the keymap gives the command name.
func (h *harness) press(name string) {
	h.t.Helper()
	for _, cmd := range commands() {
		if cmd.name == name {
			if cmd.shortcutKey == 0 {
				h.t.Fatalf("%q has no key", name)
			}
			h.tt.Key(cmd.shortcutMods, cmd.shortcutKey)
			h.tt.Frame()
			return
		}
	}
	h.t.Fatalf("no command %q", name)
}

func (h *harness) caretAt(line, col int) {
	h.t.Helper()
	h.a.activeEditor().GoTo(editor.Pos{Line: line, Col: col})
	h.tt.Frame()
}

// Implementation(s) goes to the one implementation, and Type
// Declaration lists several to choose from, as Go to Definition does.
func TestGoToImplementationAndTypeDeclaration(t *testing.T) {
	h, f := newReadingHarness(t, map[string]string{
		"a.go": "package a\n\ntype I interface{ M() }\n\nvar v I\n",
		"b.go": "package a\n\ntype T struct{}\n\nfunc (T) M() {}\n",
	})
	b := filepath.Join(h.a.root, "b.go")
	f.impl = []lsp.Location{{URI: uri.FromPath(b), Range: span(4, 9, 10)}}
	f.typ = []lsp.Location{{URI: uri.FromPath(b), Range: span(2, 5, 6)}, {URI: uri.FromPath(b), Range: span(4, 9, 10)}}
	h.open("a.go")
	h.caretAt(2, 5)
	h.press("Go to Implementation(s)")
	h.settle(func() bool { return h.a.activePath() == b && h.a.activeEditor() != nil })
	if p := h.a.activeEditor().CursorPos(); p.Line != 4 {
		t.Fatalf("Implementation(s) went to line %d", p.Line)
	}
	if len(h.a.hist.Back) != 1 || h.a.hist.Back[0].Path != filepath.Join(h.a.root, "a.go") {
		t.Fatalf("Go Back would not return: %v", h.a.hist.Back)
	}
	h.press("Go to Type Declaration")
	h.settle(func() bool { return h.a.choices != nil })
	if ch := h.a.choices; ch.title != locales.NavTypeDeclarations() || len(ch.locs) != 2 {
		t.Fatalf("choices %q, %d", ch.title, len(ch.locs))
	}
}

// Quick Definition shows the definition in a card without going there;
// Going to the definition of a declaration itself shows its usages, as
// IntelliJ's Go to Declaration or Usages: one usage is gone to, several
// are listed, none is said.
func TestGoToDefinitionAtDeclarationShowsUsages(t *testing.T) {
	h, f := newReadingHarness(t, map[string]string{
		"a.go": "package a\n\nfunc Run() {}\n",
		"b.go": "package a\n\nfunc b() { Run(); Run() }\n",
	})
	a, b := filepath.Join(h.a.root, "a.go"), filepath.Join(h.a.root, "b.go")
	h.fc.def = func(context.Context, string, lsp.Position) ([]lsp.Location, error) {
		return []lsp.Location{{URI: uri.FromPath(a), Range: span(2, 5, 8)}}, nil
	}
	f.refs = []lsp.Location{{URI: uri.FromPath(b), Range: span(2, 18, 21)}}
	h.open("a.go")
	h.caretAt(2, 6)
	h.press("Go to Definition")
	h.settle(func() bool { return h.a.activePath() == b && h.a.activeEditor() != nil })
	if got := h.a.activeEditor().CursorPos(); got != (editor.Pos{Line: 2, Col: 18}) {
		t.Fatalf("the single usage was gone to at %+v", got)
	}

	f.refs = append(f.refs, lsp.Location{URI: uri.FromPath(b), Range: span(2, 11, 14)})
	h.open("a.go")
	h.caretAt(2, 6)
	h.press("Go to Definition")
	h.settle(func() bool { return h.a.choices != nil })
	if ch := h.a.choices; ch.title != "references" || len(ch.locs) != 2 || h.a.activePath() != a {
		t.Fatalf("usages: %+v in %s", ch, h.a.activePath())
	}

	h.a.choices = nil
	f.refs = nil
	h.caretAt(2, 6)
	h.press("Go to Definition")
	h.settle(func() bool { return h.a.notice == locales.MsgNoReferencesFound() })
}

// Parameter Info shows the call's signature, and where no language
// server reads the file Cmd+P is still Go to File.
func TestQuickDefinitionAndParameterInfo(t *testing.T) {
	h, f := newReadingHarness(t, map[string]string{
		"a.go":     "package a\n\nvar v = T{}\n",
		"b.go":     "package a\n\n// T is a thing.\ntype T struct{ Field int }\n",
		"note.txt": "text\n",
	})
	a, b := filepath.Join(h.a.root, "a.go"), filepath.Join(h.a.root, "b.go")
	h.fc.def = func(context.Context, string, lsp.Position) ([]lsp.Location, error) {
		return []lsp.Location{{URI: uri.FromPath(b), Range: span(3, 5, 6)}}, nil
	}
	h.open("a.go")
	h.caretAt(2, 8)
	h.press("Quick Definition")
	h.settle(func() bool { h.tt.Frame(); return h.tt.HasText(":4") })
	if h.a.activePath() != a {
		t.Fatalf("Quick Definition went to %s", h.a.activePath())
	}
	// Escape closes the card, and so does moving the caret.
	h.tt.Key(0, ui.KeyEscape)
	h.settle(func() bool { h.tt.Frame(); return !h.tt.HasText(":4") })
	h.press("Quick Definition")
	h.settle(func() bool { h.tt.Frame(); return h.tt.HasText(":4") })
	h.caretAt(0, 0)
	h.settle(func() bool { h.tt.Frame(); return !h.tt.HasText(":4") })

	h.caretAt(2, 8)
	f.sig = &lsp.Signature{Label: "F(x int, y string)", Start: 9, End: 17}
	h.press("Parameter Info")
	h.settle(func() bool { h.tt.Frame(); return h.tt.HasText("y string") })
	f.sig = nil
	h.press("Parameter Info")
	h.settle(func() bool { return h.a.notice == locales.MsgNoParameterInfo() })
	h.open("note.txt")
	h.press("Parameter Info")
	if !h.a.quick.open {
		t.Fatal("Cmd+P in a file no server reads did not open Go to File")
	}
}

// F3 bookmarks the caret's line, shown in the gutter and kept with the
// workspace, and Cmd+F3 lists the bookmarks.
func TestBookmarks(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "one\ntwo\nthree\n", "b.txt": "b\n"}))
	h.open("a.txt")
	st := h.a.activeEditor()
	h.caretAt(2, 0)
	h.press("Toggle Bookmark")
	if len(st.GutterMarks) != 1 || st.GutterMarks[0].Line != 2 {
		t.Fatalf("gutter marks %v", st.GutterMarks)
	}
	h.open("b.txt")
	h.press("Toggle Bookmark")
	h.press("Show Bookmarks")
	h.settle(func() bool { return h.a.choices != nil })
	if ch := h.a.choices; ch.title != locales.PlacesBookmarks() || len(ch.locs) != 2 {
		t.Fatalf("choices %q, %d", ch.title, len(ch.locs))
	}
	h.a.choices = nil
	h.press("Toggle Bookmark") // b.txt's again: taken away
	h.a.captureSession()
	saved := h.a.cfg.Workspaces[h.a.root].Bookmarks
	if len(saved) != 1 || saved[0].Path != "a.txt" || saved[0].Line != 2 {
		t.Fatalf("saved %+v", saved)
	}
	h.a.bookmarks = nil
	h.a.restoreSession()
	if len(h.a.bookmarks) != 1 || h.a.bookmarks[0].Path != filepath.Join(h.a.root, "a.txt") {
		t.Fatalf("restored %+v", h.a.bookmarks)
	}
}

// Last Edit Location goes back to where the text was last edited, past
// the place of the caret; Recent Locations lists the places visited and
// edited, and the key again only the edited ones.
func TestLastEditAndRecentLocations(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{
		"a.txt": strings.Repeat("line\n", 30),
		"b.txt": strings.Repeat("other\n", 30),
	}))
	a, b := filepath.Join(h.a.root, "a.txt"), filepath.Join(h.a.root, "b.txt")
	h.open("a.txt")
	h.caretAt(20, 0)
	h.tt.Type("x")
	h.tt.Frame()
	h.open("b.txt")
	h.caretAt(0, 0)
	h.tt.Type("y")
	h.tt.Frame()
	if len(h.a.edits.List) != 2 {
		t.Fatalf("edits %v", h.a.edits.List)
	}
	h.press("Last Edit Location")
	h.settle(func() bool { return h.a.activePath() == a && h.a.activeEditor() != nil })
	if p := h.a.activeEditor().CursorPos(); p.Line != 20 {
		t.Fatalf("Last Edit Location went to line %d", p.Line)
	}
	h.press("Recent Locations")
	h.settle(func() bool { return h.a.choices != nil })
	if ch := h.a.choices; ch.title != locales.PlacesRecent() || len(ch.locs) != 1 || ch.locs[0].path != b {
		t.Fatalf("recent %q %+v", ch.title, ch.locs)
	}
	h.press("Recent Locations")
	if ch := h.a.choices; ch.title != locales.PlacesChanged() || len(ch.locs) != 1 {
		t.Fatalf("changed %q %+v", ch.title, ch.locs)
	}
}
