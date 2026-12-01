// INPUT: Markdown 文档的编辑器缓冲。
// OUTPUT: 按缓冲版本缓存的标题大纲（供 File Structure / Cmd+F12 与锚点跳转）以及词数 / 字符 / CJK 统计（供状态栏）。
// POS: Markdown 的结构分析与写作统计，替代无 LSP 时的符号列表。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"strings"
	"unicode"

	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
)

// markdownHeading is a heading in a Markdown document, in document order.
type markdownHeading struct {
	Level int
	Title string
	Slug  string
	Line  int // 0-based line in the buffer
}

// markdownStats summarizes a Markdown document's words, characters, and CJK runes.
type markdownStats struct {
	Words int
	Chars int
	CJK   int
}

type markdownOutlineCache struct {
	version  uint64
	headings []markdownHeading
}

type markdownStatsCache struct {
	version uint64
	stats   markdownStats
}

// markdownHeadings returns d's headings in document order, cached per buffer version.
func markdownHeadings(d *doc) []markdownHeading {
	if d == nil || d.buf == nil || !isMarkdown(d.path) {
		return nil
	}
	ver := d.buf.Version()
	if d.mdOutline != nil && d.mdOutline.version == ver {
		return d.mdOutline.headings
	}
	headings := parseMarkdownHeadings(d.buf.String())
	d.mdOutline = &markdownOutlineCache{version: ver, headings: headings}
	return headings
}

func parseMarkdownHeadings(src string) []markdownHeading {
	md := parser.New(parser.Default | parser.ExtDollarMath)
	md.Set(src)
	var out []markdownHeading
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
		out = append(out, markdownHeading{
			Level: max(1, min(int(b.Level), 6)),
			Title: title,
			Slug:  markdown.Slug(title),
			Line:  line,
		})
	}
	return out
}

func markdownHeadingLineBySlug(d *doc, slug string) (int, bool) {
	want := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(slug), "#"))
	if want == "" {
		return 0, false
	}
	for _, h := range markdownHeadings(d) {
		if h.Slug == want {
			return h.Line, true
		}
	}
	return 0, false
}

// markdownWordStats returns d's cached word/character/CJK counts.
func markdownWordStats(d *doc) markdownStats {
	if d == nil || d.buf == nil || !isMarkdown(d.path) {
		return markdownStats{}
	}
	ver := d.buf.Version()
	if d.mdStats != nil && d.mdStats.version == ver {
		return d.mdStats.stats
	}
	stats := countMarkdownText(d.buf.String())
	d.mdStats = &markdownStatsCache{version: ver, stats: stats}
	return stats
}

// countMarkdownText counts words (each CJK rune counts as 1 word, and each
// contiguous non-CJK letter/number run counts as 1 word), non-newline
// characters, and CJK runes.
func countMarkdownText(text string) markdownStats {
	var s markdownStats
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
