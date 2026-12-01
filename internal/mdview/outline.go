// INPUT: Markdown 文档的编辑器缓冲。
// OUTPUT: 按缓冲版本缓存的标题大纲（供 File Structure / Cmd+F12 与锚点跳转）以及词数 / 字符 / CJK 统计（供状态栏）。
// POS: Markdown 的结构分析与写作统计，替代无 LSP 时的符号列表。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package mdview

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// Heading is a heading in a Markdown document, in document order.
type Heading struct {
	Level int
	Title string
	Slug  string
	Line  int // 0-based line in the buffer
}

// Stats summarizes a Markdown document's words, characters, and CJK runes.
type Stats struct {
	Words int
	Chars int
	CJK   int
}

// Headings returns the document's headings in order, cached per buffer version.
func (s *State) Headings(buf *editor.Buffer) []Heading {
	if s == nil || buf == nil {
		return nil
	}
	ver := buf.Version()
	if s.outlineSet && s.outlineVer == ver {
		return s.headings
	}
	s.headings = ParseHeadings(buf.String())
	s.outlineVer, s.outlineSet = ver, true
	return s.headings
}

// HeadingLineBySlug resolves a GitHub heading slug to its 0-based buffer line.
func (s *State) HeadingLineBySlug(buf *editor.Buffer, slug string) (int, bool) {
	want := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(slug), "#"))
	if want == "" {
		return 0, false
	}
	for _, h := range s.Headings(buf) {
		if h.Slug == want {
			return h.Line, true
		}
	}
	return 0, false
}

// Stats returns the document's cached word, character, and CJK counts.
func (s *State) Stats(buf *editor.Buffer) Stats {
	if s == nil || buf == nil {
		return Stats{}
	}
	ver := buf.Version()
	if s.statsSet && s.statsVer == ver {
		return s.stats
	}
	s.stats = CountText(buf.String())
	s.statsVer, s.statsSet = ver, true
	return s.stats
}

// ParseHeadings extracts all ATX and Setext headings from Markdown source.
func ParseHeadings(src string) []Heading {
	md := parser.New(parser.Default | parser.ExtDollarMath)
	md.Set(src)
	var out []Heading
	line, off := 0, 0
	for i := 1; i < md.Len(); i++ {
		b := md.Block(i)
		if b.Kind != parser.Heading {
			continue
		}
		start := min(b.Start, len(src))
		if start < off {
			line, off = 0, 0
		}
		line += strings.Count(src[off:start], "\n")
		off = start
		title := strings.Join(strings.Fields(parser.PlainText(md.Inlines(i))), " ")
		if title == "" {
			continue
		}
		out = append(out, Heading{
			Level: max(1, min(int(b.Level), 6)),
			Title: title,
			Slug:  markdown.Slug(title),
			Line:  line,
		})
	}
	return out
}

// CountText counts words (each CJK rune counts as 1 word, and each contiguous
// non-CJK letter/number run counts as 1 word), non-newline characters, and CJK
// runes.
func CountText(text string) Stats {
	var s Stats
	inWord := false
	for _, r := range text {
		if r == '\n' || r == '\r' {
			inWord = false
			continue
		}
		s.Chars++
		switch {
		case isCJKRune(r):
			s.CJK++
			s.Words++
			inWord = false
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			if !inWord {
				s.Words++
				inWord = true
			}
		case r == '\'' || r == '’' || r == '-':
			// Keep hyphenated/apostrophe words as one word when already inside a word.
		default:
			inWord = false
		}
	}
	return s
}

func isCJKRune(r rune) bool {
	return unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul)
}
