package app

import (
	"os"
	"testing"
	"time"

	"revtrail/internal/annotations"
)

func TestMarkdownReaderControlsAndHighlightAnnotations(t *testing.T) {
	const body = "# AI Enterprise Report\n\nFrontier firms are accelerating adoption across teams.\n\nSecond paragraph with **bold** emphasis.\n"
	root := gitRepo(t, map[string]string{"report.md": body})
	h := newHarness(t, root)
	d := h.open("report.md")
	h.frame()

	// Seed a local annotation without touching report.md on disk.
	now := time.Now().UTC()
	if err := annotations.Save(d.path, []annotations.Entry{{
		ID:        "md-1",
		Kind:      annotations.KindMarkdown,
		Color:     annotations.Green,
		Quote:     "accelerating adoption",
		Prefix:    "Frontier firms are ",
		Suffix:    " across teams.",
		BlockHint: 24,
		Note:      "Core takeaway",
		CreatedAt: now,
		UpdatedAt: now,
	}}); err != nil {
		t.Fatal(err)
	}

	h.a.setMarkdownMode(h.a.focus, markdownRendered)
	h.frame()

	// Reader toolbar controls show up (font sizing, layout width, highlights toggle).
	if !h.tt.HasText("15.5pt") || !h.tt.HasText("Highlights & Notes") {
		t.Fatalf("missing Markdown reader toolbar controls: %q", h.tt.Texts())
	}

	// Adjust font size up and verify it persists into app config.
	if err := h.tt.Click("Increase font size"); err != nil {
		t.Fatalf("click A+ failed: %v", err)
	}
	h.frame()
	if !h.tt.HasText("16.5pt") {
		t.Fatalf("expected font size 16.5pt after A+, got %q", h.tt.Texts())
	}
	if h.a.cfg.MarkdownFontSize() != 16.5 {
		t.Fatalf("expected ReaderFontSize persisted to config, got %v", h.a.cfg.MarkdownFontSize())
	}

	// Open the highlights sidebar and verify the saved quote and note appear.
	if err := h.tt.Click("Highlights & Notes"); err != nil {
		t.Fatalf("click Highlights & Notes failed: %v", err)
	}
	h.frame()
	if !h.tt.HasText("Core takeaway") {
		t.Fatalf("expected annotation note in sidebar: %q", h.tt.Texts())
	}

	// Original Markdown file on disk must remain completely untouched.
	raw, err := os.ReadFile(d.path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != body {
		t.Fatalf("annotations modified source Markdown file on disk")
	}
}
