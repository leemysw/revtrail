// INPUT: 文档路径、荧光笔批注条目与 internal/appdir 本机配置目录。
// OUTPUT: Color、Kind、Rect、Entry 数据模型与 Load、Save、Rename、SortEntries、NewID。
// POS: Markdown、PDF 与 HTML 批注共享的纯领域存储层，不修改被阅读的原文件。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package annotations

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"revtrail/internal/appdir"
)

// Color names one of the five highlighter marker colors.
type Color string

const (
	Yellow Color = "yellow"
	Green  Color = "green"
	Blue   Color = "blue"
	Pink   Color = "pink"
	Purple Color = "purple"
)

// Colors lists all highlighter colors in toolbar order.
var Colors = []Color{Yellow, Green, Blue, Pink, Purple}

// NormalizeColor coerces an empty or unknown color to Yellow.
func NormalizeColor(c Color) Color {
	switch c {
	case Yellow, Green, Blue, Pink, Purple:
		return c
	default:
		return Yellow
	}
}

// Kind tells whether an annotation belongs to a Markdown, PDF, or HTML document.
type Kind string

const (
	KindMarkdown Kind = "markdown"
	KindPDF      Kind = "pdf"
	KindHTML     Kind = "html"
)

// Rect is a normalized rectangle in [0..1] top-left page coordinates.
type Rect struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
	W float64 `json:"w"`
	H float64 `json:"h"`
}

// Entry is a single highlighter mark and optional note attached to a document.
type Entry struct {
	ID        string    `json:"id"`
	Kind      Kind      `json:"kind"`
	Color     Color     `json:"color"`
	Quote     string    `json:"quote"`
	Prefix    string    `json:"prefix,omitempty"`
	Suffix    string    `json:"suffix,omitempty"`
	BlockHint int       `json:"block_hint,omitempty"`
	Page      int       `json:"page,omitempty"`
	Rects     []Rect    `json:"rects,omitempty"`
	Note      string    `json:"note,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type fileRecord struct {
	Version int     `json:"version"`
	Path    string  `json:"path"`
	Entries []Entry `json:"entries"`
}

var storeMu sync.Mutex

// NewID returns a short random hex identifier for a new annotation entry.
func NewID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func canonicalPath(path string) string {
	if path == "" {
		return ""
	}
	clean := filepath.Clean(path)
	if abs, err := filepath.Abs(clean); err == nil {
		clean = abs
	}
	if real, err := filepath.EvalSymlinks(clean); err == nil {
		return real
	}
	if dir, err := filepath.EvalSymlinks(filepath.Dir(clean)); err == nil {
		return filepath.Join(dir, filepath.Base(clean))
	}
	return clean
}

func storageFile(docPath string) (string, error) {
	canon := canonicalPath(docPath)
	if canon == "" {
		return "", errors.New("empty document path")
	}
	sum := sha256.Sum256([]byte(canon))
	return appdir.ConfigPath("annotations", hex.EncodeToString(sum[:16])+".json")
}

// Load reads all annotations saved for docPath, returning an empty slice
// when none exist yet.
func Load(docPath string) ([]Entry, error) {
	storeMu.Lock()
	defer storeMu.Unlock()
	p, err := storageFile(docPath)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rec fileRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return nil, err
	}
	for i := range rec.Entries {
		rec.Entries[i].Color = NormalizeColor(rec.Entries[i].Color)
		if rec.Entries[i].ID == "" {
			rec.Entries[i].ID = NewID()
		}
	}
	SortEntries(rec.Entries)
	return rec.Entries, nil
}

// Save atomically persists entries for docPath. An empty slice removes
// the sidecar file so no stale empty files accumulate.
func Save(docPath string, entries []Entry) error {
	storeMu.Lock()
	defer storeMu.Unlock()
	p, err := storageFile(docPath)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		err := os.Remove(p)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	out := make([]Entry, len(entries))
	copy(out, entries)
	for i := range out {
		out[i].Color = NormalizeColor(out[i].Color)
		if out[i].ID == "" {
			out[i].ID = NewID()
		}
	}
	SortEntries(out)
	rec := fileRecord{
		Version: 1,
		Path:    canonicalPath(docPath),
		Entries: out,
	}
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	dir := filepath.Dir(p)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".annot-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, p)
}

// Rename moves saved annotations when a document is renamed on disk.
func Rename(oldPath, newPath string) error {
	if oldPath == "" || newPath == "" || oldPath == newPath {
		return nil
	}
	entries, err := Load(oldPath)
	if err != nil || len(entries) == 0 {
		return err
	}
	if err := Save(newPath, entries); err != nil {
		return err
	}
	return Save(oldPath, nil)
}

// SortEntries orders annotations in document reading order: by page and
// top-to-bottom rectangle for PDFs, and by block hint then creation time
// for Markdown documents.
func SortEntries(entries []Entry) {
	slices.SortStableFunc(entries, func(a, b Entry) int {
		if a.Kind == KindPDF && b.Kind == KindPDF {
			if c := cmp.Compare(a.Page, b.Page); c != 0 {
				return c
			}
			ay, by := firstY(a.Rects), firstY(b.Rects)
			if c := cmp.Compare(ay, by); c != 0 {
				return c
			}
			ax, bx := firstX(a.Rects), firstX(b.Rects)
			if c := cmp.Compare(ax, bx); c != 0 {
				return c
			}
		} else {
			if c := cmp.Compare(a.BlockHint, b.BlockHint); c != 0 {
				return c
			}
		}
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return strings.Compare(a.ID, b.ID)
	})
}

func firstY(rs []Rect) float64 {
	if len(rs) == 0 {
		return 0
	}
	return rs[0].Y
}

func firstX(rs []Rect) float64 {
	if len(rs) == 0 {
		return 0
	}
	return rs[0].X
}
