package app

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/lsp"
	"revtrail/internal/uri"
	"revtrail/locales"
)

// JavaScript files have no language server until Settings turns
// JavaScript on: Go to Definition says so and offers the settings. Turned
// on, the open JavaScript documents go to tsrs and Go to Definition
// works; turned off, they leave it and their diagnostics go. TypeScript
// is tsrs's all along.
func TestJavaScriptIntelligenceIsOffByDefault(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{
		"a.js": "import { hello } from './b.js'\n\nhello()\n",
		"b.js": "export function hello() {}\n",
		"c.ts": "export const c = 1\n",
	}))
	h.a.cfg.Trust(h.a.root)
	h.a.langs[langTS].server = serverOf(h.a.root, h.fc)
	t.Cleanup(func() { h.a.langs[langTS].server.StopWait(time.Second) })
	a, b := filepath.Join(h.a.root, "a.js"), filepath.Join(h.a.root, "b.js")
	h.fc.def = func(context.Context, string, lsp.Position) ([]lsp.Location, error) {
		return []lsp.Location{{URI: uri.FromPath(b), Range: span(0, 16, 21)}}, nil
	}
	logged := func(s string) bool {
		h.fc.mu.Lock()
		defer h.fc.mu.Unlock()
		return slices.Contains(h.fc.log, s)
	}

	if h.a.cfg.JavaScript {
		t.Fatal("JavaScript is on by default")
	}
	if h.a.serverFor(filepath.Join(h.a.root, "c.ts")) == nil {
		t.Fatal("TypeScript has no language server")
	}
	h.open("a.js")
	h.caretAt(2, 1)
	h.press("Go to Definition")
	if h.a.notice != locales.MsgJavaScriptIntelligenceIsOff() {
		t.Fatalf("notice %q", h.a.notice)
	}
	if n := h.a.notices.balloon; n == nil || n.msg != locales.MsgJavaScriptIntelligenceIsOff() || len(n.actions) != 1 || n.actions[0].label != locales.Settings() {
		t.Fatalf("no notification offering the settings: %+v", n)
	}
	if logged("open a.js") || logged("definition") {
		t.Fatalf("a JavaScript file went to tsrs while off: %q", h.fc.log)
	}

	h.a.settings.pane = "intelligence"
	settings := ui.NewTester(h.a.settingsView, 900, 680)
	if err := settings.Click(locales.MsgUseTsrsForJavaScript()); err != nil {
		t.Fatalf("%v: %q", err, settings.Texts())
	}
	if !h.a.cfg.JavaScript {
		t.Fatal("the switch did not turn JavaScript on")
	}
	h.frame()
	h.settle(func() bool { return logged("open a.js") })
	h.press("Go to Definition")
	h.settle(func() bool { return h.a.activePath() == b && h.a.activeEditor() != nil })
	if got := h.a.activeEditor().CursorPos(); got != (editor.Pos{Line: 0, Col: 16}) {
		t.Fatalf("the definition opened at %+v", got)
	}

	d := h.a.docs[a]
	d.diagnostics, d.diagnosticVersion, d.diagnosed = []editor.Diagnostic{{Start: 0, End: 6, Message: "x"}}, d.buf.Version(), true
	if err := settings.Click(locales.MsgUseTsrsForJavaScript()); err != nil {
		t.Fatal(err)
	}
	h.frame()
	h.settle(func() bool { return logged("close a.js") })
	if h.a.cfg.JavaScript || d.diagnostics != nil || d.diagnosed {
		t.Fatalf("turned off: on %v, diagnostics %v", h.a.cfg.JavaScript, d.diagnostics)
	}
}
