package mdview

import (
	"testing"

	"github.com/egoist/mygo/ui/markdown/parser"

	"revtrail/internal/annotations"
)

func TestResolveDocumentAnnotationsUniqueOccurrence(t *testing.T) {
	const src = "Go is fast.\n\nWe like Go a lot.\n\nGo again at the end.\n"
	md := parser.New(parser.Default | parser.ExtDollarMath)
	md.Set(src)

	entries := []annotations.Entry{{
		ID:        "a1",
		Kind:      annotations.KindMarkdown,
		Color:     annotations.Yellow,
		Quote:     "Go",
		Prefix:    "",
		Suffix:    " is fast.",
		BlockHint: 0,
	}}

	hits := ResolveDocumentAnnotations(md, entries)
	total := 0
	var matchedBlock int
	for bi, list := range hits {
		total += len(list)
		matchedBlock = bi
	}
	if total != 1 {
		t.Fatalf("expected exactly 1 highlight across entire document, got %d (%+v)", total, hits)
	}
	if got := md.Lines(matchedBlock); got != "Go is fast.\n" {
		t.Fatalf("highlighted wrong paragraph: %q", got)
	}

	// Disambiguate purely by BlockHint when prefix/suffix are empty.
	secondHint := EstimateSourceOffset(src, "We like Go a lot.", "Go", "We like ")
	hits2 := ResolveDocumentAnnotations(md, []annotations.Entry{{
		ID:        "a2",
		Kind:      annotations.KindMarkdown,
		Color:     annotations.Green,
		Quote:     "Go",
		BlockHint: secondHint,
	}})
	total = 0
	for bi, list := range hits2 {
		total += len(list)
		matchedBlock = bi
	}
	if total != 1 {
		t.Fatalf("expected exactly 1 highlight by BlockHint, got %d", total)
	}
	if got := md.Lines(matchedBlock); got != "We like Go a lot.\n" {
		t.Fatalf("BlockHint highlighted wrong paragraph: %q", got)
	}
}

func TestEstimateSourceOffsetAcrossInlineMarkdown(t *testing.T) {
	const src = "# Intro\n\nFirst paragraph with **bold words** and [a link](https://example.com).\n\nSecond paragraph with `inline code` and **more bold**.\n"
	off1 := EstimateSourceOffset(src, "First paragraph with bold words and a link.", "bold words", "First paragraph with ")
	off2 := EstimateSourceOffset(src, "Second paragraph with inline code and more bold.", "more bold", "inline code and ")
	if off1 <= 0 || off2 <= 0 {
		t.Fatalf("expected positive offsets for styled paragraphs, got off1=%d off2=%d", off1, off2)
	}
	if off1 >= off2 {
		t.Fatalf("expected reading order off1 < off2, got off1=%d off2=%d", off1, off2)
	}
}
