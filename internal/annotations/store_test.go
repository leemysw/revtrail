package annotations

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStoreSaveLoadRenameAndDelete(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("APPDATA", home)

	work := t.TempDir()
	doc := filepath.Join(work, "article.md")
	if err := os.WriteFile(doc, []byte("# Title\n\nHello world.\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	got, err := Load(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty annotations, got %d", len(got))
	}

	now := time.Now().UTC().Truncate(time.Second)
	in := []Entry{
		{ID: "b", Kind: KindMarkdown, Color: Pink, Quote: "second", BlockHint: 40, CreatedAt: now, UpdatedAt: now},
		{ID: "a", Kind: KindMarkdown, Color: Yellow, Quote: "first", Note: "key point", BlockHint: 10, CreatedAt: now, UpdatedAt: now},
	}
	if err := Save(doc, in); err != nil {
		t.Fatal(err)
	}
	got, err = Load(doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("unexpected loaded order: %+v", got)
	}
	if got[0].Note != "key point" || got[1].Color != Pink {
		t.Fatalf("unexpected entry fields: %+v", got)
	}

	moved := filepath.Join(work, "renamed.md")
	if err := os.Rename(doc, moved); err != nil {
		t.Fatal(err)
	}
	if err := Rename(doc, moved); err != nil {
		t.Fatal(err)
	}
	oldEntries, err := Load(doc)
	if err != nil || len(oldEntries) != 0 {
		t.Fatalf("old path should have no annotations: %v, %+v", err, oldEntries)
	}
	movedEntries, err := Load(moved)
	if err != nil || len(movedEntries) != 2 {
		t.Fatalf("moved path should keep 2 annotations: %v, %+v", err, movedEntries)
	}

	if err := Save(moved, nil); err != nil {
		t.Fatal(err)
	}
	cleared, err := Load(moved)
	if err != nil || len(cleared) != 0 {
		t.Fatalf("expected annotations cleared: %v, %+v", err, cleared)
	}
}

func TestSortPDFEntriesByPageAndPosition(t *testing.T) {
	entries := []Entry{
		{ID: "p2", Kind: KindPDF, Page: 1, Rects: []Rect{{X: 0.1, Y: 0.2, W: 0.3, H: 0.03}}},
		{ID: "p1b", Kind: KindPDF, Page: 0, Rects: []Rect{{X: 0.1, Y: 0.6, W: 0.3, H: 0.03}}},
		{ID: "p1a", Kind: KindPDF, Page: 0, Rects: []Rect{{X: 0.1, Y: 0.1, W: 0.3, H: 0.03}}},
	}
	SortEntries(entries)
	if entries[0].ID != "p1a" || entries[1].ID != "p1b" || entries[2].ID != "p2" {
		t.Fatalf("unexpected PDF sort order: %+v", entries)
	}
}
