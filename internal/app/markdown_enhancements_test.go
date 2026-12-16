package app

import (
	"path/filepath"
	"testing"

	"github.com/caelyreth/untie"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/mdview"
)

func TestMarkdownTaskCheckboxToggle(t *testing.T) {
	src := "# Plan\n\n- [ ] Write docs\n- [x] Ship release\n- [ ] Mention [ ] literally\n"
	h, d := markdownHarness(t, map[string]string{"README.md": src}, markdownRendered)

	var boxes []ui.AccessInfo
	for _, a := range h.tt.AccessAll() {
		if a.Role == ui.RoleCheckBox {
			boxes = append(boxes, a)
		}
	}
	if len(boxes) != 3 {
		t.Fatalf("got %d task checkboxes, want 3", len(boxes))
	}
	// Click the first task box (- [ ] Write docs -> - [x] Write docs).
	b0 := boxes[0].Bounds
	h.tt.ClickAt(ui.Point{X: b0.X + b0.W/2, Y: b0.Y + b0.H/2})
	h.frame()
	if got := d.buf.Line(2); got != "- [x] Write docs" {
		t.Fatalf("line 3 after check = %q, want %q", got, "- [x] Write docs")
	}

	// Uncheck the second task box directly via mdview.ToggleTask (1-based line 4).
	mdview.ToggleTask(d.buf, 4, false)
	if got := d.buf.Line(3); got != "- [ ] Ship release" {
		t.Fatalf("line 4 after uncheck = %q, want %q", got, "- [ ] Ship release")
	}

	// Checking line 5 must only replace the prefix checkbox, not the literal "[ ]" in body.
	mdview.ToggleTask(d.buf, 5, true)
	if got := d.buf.Line(4); got != "- [x] Mention [ ] literally" {
		t.Fatalf("line 5 = %q, want %q", got, "- [x] Mention [ ] literally")
	}
}

func TestMarkdownCodeLinkAndLineJump(t *testing.T) {
	src := "Inspect `src/main.go:3` and `docs/guide.md#install` and `not-a-file`.\n"
	mainGo := "package main\n\nfunc main() {}\n"
	guide := "# Guide\n\n## Install\n\nSteps.\n"
	h, d := markdownHarness(t, map[string]string{
		"README.md":     src,
		"src/main.go":   mainGo,
		"docs/guide.md": guide,
	}, markdownRendered)

	if dest, ok := d.mdState().CodeLink(d.path, d.untitled, d.buf, h.a.root, "src/main.go:3"); !ok || dest != "src/main.go:3" {
		t.Fatalf("code link for src/main.go:3 = (%q, %v), want ok", dest, ok)
	}
	if _, ok := d.mdState().CodeLink(d.path, d.untitled, d.buf, h.a.root, "not-a-file"); ok {
		t.Fatal("non-existent code token unexpectedly linked")
	}

	// Clicking the inline code link opens src/main.go and jumps to line 3 (0-based 2).
	if err := h.clickLink("src/main.go:3"); err != nil {
		t.Fatalf("click code link failed: %v (texts: %q)", err, h.tt.Texts())
	}
	wantMain := filepath.Join(h.a.root, "src", "main.go")
	h.settle(func() bool {
		return h.a.focus.active == wantMain && h.a.activeEditor() != nil
	})
	h.frame()
	if st := h.a.activeEditor(); st == nil || st.CursorPos().Line != 2 {
		t.Fatalf("cursor line = %v, want 2", st.CursorPos().Line)
	}

	// Following docs/guide.md#install opens guide.md and sets preview anchor + caret line.
	d.mdState().OpenLink(d.path, d.untitled, "docs/guide.md#install", h.a.markdownHost(h.a.focus, d))
	wantGuide := filepath.Join(h.a.root, "docs", "guide.md")
	h.settle(func() bool {
		return h.a.focus.active == wantGuide && h.a.activeEditor() != nil
	})
	h.frame()
	gd := h.a.docs[wantGuide]
	if gd == nil || gd.md == nil || gd.md.Options == nil || gd.md.Options.Anchor() != "install" {
		t.Fatalf("guide anchor = %+v, want install", gd.md)
	}
	if st := h.a.activeEditor(); st == nil || st.CursorPos().Line != 2 {
		t.Fatalf("guide caret line = %d, want 2", st.CursorPos().Line)
	}
}

func TestMarkdownOutlineInFileStructureAndSidebar(t *testing.T) {
	src := "# Overview\n\nIntro.\n\n## Getting Started\n\nText.\n\n### Details\n\nBody.\n"
	h, d := markdownHarness(t, map[string]string{"README.md": src}, markdownSource)
	// Untrusted workspace must still expose Markdown headings without LSP.
	h.a.cfg.Trusted = nil

	headings := markdownHeadings(d)
	if len(headings) != 3 {
		t.Fatalf("got %d headings, want 3: %+v", len(headings), headings)
	}
	if headings[1].Title != "Getting Started" || headings[1].Level != 2 || headings[1].Slug != "getting-started" || headings[1].Line != 4 {
		t.Fatalf("heading[1] = %+v, unexpected", headings[1])
	}

	// Cmd+F12 (@) file structure lists and jumps to Markdown headings.
	h.a.openQuickPanel("@")
	h.a.rankQuick()
	if len(h.a.quick.symbols) != 3 {
		t.Fatalf("quick @ symbols = %d, want 3", len(h.a.quick.symbols))
	}
	h.a.chooseQuick(2) // ### Details (line 8)
	h.frame()
	if st := h.a.activeEditor(); st == nil || st.CursorPos().Line != 8 {
		t.Fatalf("caret after choosing heading = %d, want 8", st.CursorPos().Line)
	}
	if d.md == nil || d.md.Options == nil || d.md.Options.Anchor() != "details" {
		t.Fatalf("preview anchor = %+v, want details", d.md)
	}

	// Structure sidebar renders headings when navStructure is active.
	h.a.sidebarOff = false
	h.a.navigator = navStructure
	h.frame()
	if !h.tt.HasText("Getting Started") || !h.tt.HasText("Details") {
		t.Fatalf("structure sidebar missing Markdown headings: %q", h.tt.Texts())
	}
}

func TestMarkdownWordStatsAndStatusBar(t *testing.T) {
	src := "# Hello World\n\n今天用 Go 写 Markdown 文档。\n"
	h, d := markdownHarness(t, map[string]string{"README.md": src}, markdownSource)

	stats := markdownWordStats(d)
	// Words: Hello(1) World(2) 今(3) 天(4) 用(5) Go(6) 写(7) Markdown(8) 文(9) 档(10) = 10
	if stats.Words != 10 || stats.CJK != 6 {
		t.Fatalf("stats = %+v, want Words=10 CJK=6", stats)
	}
	h.frame()
	if !h.tt.HasText("10 words") {
		t.Fatalf("status bar missing word count: %q", h.tt.Texts())
	}
}

func TestMarkdownWritingAssist(t *testing.T) {
	h, d := markdownHarness(t, map[string]string{"README.md": "- [x] Done"}, markdownSource)
	st := h.a.activeEditor()
	if st == nil {
		t.Fatal("missing editor state")
	}

	// 1. Task list continuation on Enter works through the wired st.OnInput hook.
	end := d.buf.Len()
	st.Select(end, end)
	if st.OnInput == nil || !st.OnInput(editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyEnter}) {
		t.Fatal("Enter did not continue task list via st.OnInput")
	}
	if got := d.buf.String(); got != "- [x] Done\n- [ ] " {
		t.Fatalf("after Enter on task = %q", got)
	}

	// 2. Enter on the now-empty task item clears the prefix and exits the list.
	if !h.a.markdownInput(d, st, editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyEnter}) {
		t.Fatal("Enter on empty item did not exit list")
	}
	if got := d.buf.String(); got != "- [x] Done\n" {
		t.Fatalf("after exiting empty task = %q", got)
	}

	// 3. Ordered list continuation increments the number.
	d.buf.Set("1. First")
	st.Select(d.buf.Len(), d.buf.Len())
	if !h.a.markdownInput(d, st, editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyEnter}) {
		t.Fatal("Enter did not continue ordered list")
	}
	if got := d.buf.String(); got != "1. First\n2. " {
		t.Fatalf("after ordered Enter = %q", got)
	}

	// 4. Tab indents list item, Shift+Tab outdents it.
	if !h.a.markdownInput(d, st, editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyTab}) {
		t.Fatal("Tab did not indent list item")
	}
	if got := d.buf.Line(1); got != "  2. " {
		t.Fatalf("after Tab = %q, want %q", got, "  2. ")
	}
	if !h.a.markdownInput(d, st, editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyTab, Mods: ui.Shift}) {
		t.Fatal("Shift+Tab did not outdent list item")
	}
	if got := d.buf.Line(1); got != "2. " {
		t.Fatalf("after Shift+Tab = %q, want %q", got, "2. ")
	}

	// 5. Selection wrapping with * keeps inner text selected (chainable to **bold**), and [ creates [text](|).
	d.buf.Set("hello world")
	st.Select(0, 5)
	if !h.a.markdownInput(d, st, editor.InputEvent{Kind: editor.InputText, Text: "*"}) {
		t.Fatal("* did not wrap selection")
	}
	if got := d.buf.String(); got != "*hello* world" {
		t.Fatalf("after * wrap = %q", got)
	}
	if got := st.SelectedText(); got != "hello" {
		t.Fatalf("inner text not kept selected: %q", got)
	}
	if !h.a.markdownInput(d, st, editor.InputEvent{Kind: editor.InputText, Text: "["}) {
		t.Fatal("[ did not wrap selection")
	}
	if got := d.buf.String(); got != "*[hello]()* world" {
		t.Fatalf("after [ wrap = %q", got)
	}
	if caret := st.Cursor(); caret != len("*[hello](") {
		t.Fatalf("caret after [ wrap = %d, want %d", caret, len("*[hello]("))
	}

	// 6. Smart URL paste over selection creates [text](url).
	d.buf.Set("Read docs")
	st.Select(5, 9)
	if !mdview.HandleSmartURLPaste(st, st.Selection(), "https://example.com/guide") {
		t.Fatal("smart URL paste did not trigger")
	}
	if got := d.buf.String(); got != "Read [docs](https://example.com/guide)" {
		t.Fatalf("after smart URL paste = %q", got)
	}

	// 7. Inside fenced code block, Enter must NOT continue list markers.
	d.buf.Set("```md\n- item")
	st.Select(d.buf.Len(), d.buf.Len())
	if h.a.markdownInput(d, st, editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyEnter}) {
		t.Fatal("Enter inside code fence unexpectedly triggered list continuation")
	}
}

func TestMarkdownMathRendering(t *testing.T) {
	// If the host has a system OpenType MATH font (e.g. macOS STIXTwoMath),
	// verify untie lays out both inline TeX and display Typst cleanly.
	if mdview.HasMathRenderer() {
		if box, ok := mdview.LayoutMathBox(`E = mc^2`, untie.TeX, untie.Inline, 14); !ok || box.Width <= 0 {
			t.Fatalf("inline TeX layout failed: ok=%v box=%+v", ok, box)
		}
		if box, ok := mdview.LayoutMathBox(`sum_(i=1)^n i`, untie.Typst, untie.Display, 17); !ok || box.Width <= 0 {
			t.Fatalf("display Typst layout failed: ok=%v box=%+v", ok, box)
		}
	}

	// Previewing a document containing inline math, display math, and ```math block must not panic.
	src := "Inline $x^2 + y^2 = z^2$ and:\n\n$$\\frac{1}{2}$$\n\n```math\n\\int_0^1 x\\,dx\n```\n"
	h, _ := markdownHarness(t, map[string]string{"README.md": src}, markdownRendered)
	if !h.tt.HasText("Inline") {
		t.Fatalf("math preview failed to render surrounding text: %q", h.tt.Texts())
	}
}

func TestMarkdownNonMarkdownIgnoresWritingAssist(t *testing.T) {
	root := gitRepo(t, map[string]string{"main.go": "- item"})
	h := newHarness(t, root)
	h.tt = ui.NewTester(h.a.view, 1100, 700)
	d := h.open("main.go")
	st := h.a.activeEditor()
	st.Select(d.buf.Len(), d.buf.Len())
	if h.a.markdownInput(d, st, editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyEnter}) {
		t.Fatal("non-markdown file triggered markdown writing assist")
	}
	if st.OnInput != nil && st.OnInput(editor.InputEvent{Kind: editor.InputKeyDown, Key: ui.KeyEnter}) {
		t.Fatal("non-markdown st.OnInput should not handle Enter as Markdown list continuation")
	}
	if got := d.buf.String(); got != "- item" {
		t.Fatalf("non-markdown buffer modified: %q", got)
	}
	_ = editor.Pos{}
}
