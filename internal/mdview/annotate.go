// INPUT: Markdown 解析块、本机批注列表（internal/annotations）与共享批注界面（internal/annotui）。
// OUTPUT: 阅读排版主题、文档级唯一批注锚定、局部焦点高亮渲染、就近悬浮荧光笔条与阅读工具栏。
// POS: Markdown 长文阅读体验优化与无侵入荧光笔批注实现。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package mdview

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"revtrail/internal/annotations"
	"revtrail/internal/annotui"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

const (
	defaultReaderFontSize float32 = 15.5
	minReaderFontSize     float32 = 13
	maxReaderFontSize     float32 = 22
	comfortReaderWidth    float32 = 720
	wideReaderWidth       float32 = 980
)

type mdSelection struct {
	quote  string
	prefix string
	suffix string
	hint   int
}

func (s *State) readerFontSize(host Host) float32 {
	if host.ReaderFontSize != nil {
		if sz := host.ReaderFontSize(); sz >= minReaderFontSize && sz <= maxReaderFontSize {
			return sz
		}
	}
	return defaultReaderFontSize
}

func (s *State) readerWide(host Host) bool {
	if host.ReaderWide != nil {
		return host.ReaderWide()
	}
	return false
}

func (s *State) ensureAnnotationsLoaded(docPath string, untitled bool) {
	if untitled || docPath == "" {
		return
	}
	if s.annotsLoaded && s.annotsPath == docPath {
		return
	}
	s.annotsLoaded = true
	s.annotsPath = docPath
	entries, err := annotations.Load(docPath)
	if err != nil {
		entries = nil
	}
	s.annots = entries
	s.resolvedDoc = nil
}

func (s *State) saveAnnotations(docPath string, untitled bool, entries []annotations.Entry) {
	annotations.SortEntries(entries)
	s.annots = entries
	s.resolvedDoc = nil
	s.annotsRev.Set(s.annotsRev.Peek() + 1)
	if !untitled && docPath != "" {
		_ = annotations.Save(docPath, entries)
	}
}

func (s *State) addAnnotation(docPath string, untitled bool, sel mdSelection, color annotations.Color, note string) annotations.Entry {
	now := time.Now().UTC()
	entry := annotations.Entry{
		ID:        annotations.NewID(),
		Kind:      annotations.KindMarkdown,
		Color:     annotations.NormalizeColor(color),
		Quote:     sel.quote,
		Prefix:    sel.prefix,
		Suffix:    sel.suffix,
		BlockHint: sel.hint,
		Note:      strings.TrimSpace(note),
		CreatedAt: now,
		UpdatedAt: now,
	}
	cur := append([]annotations.Entry(nil), s.annots...)
	cur = append(cur, entry)
	s.saveAnnotations(docPath, untitled, cur)
	s.annotFocused.Set(entry.ID)
	if entry.Note != "" {
		s.annotSidebar.Set(true)
	}
	return entry
}

func (s *State) updateAnnotation(docPath string, untitled bool, id string, color annotations.Color, note string) {
	cur := append([]annotations.Entry(nil), s.annots...)
	for i := range cur {
		if cur[i].ID == id {
			cur[i].Color = annotations.NormalizeColor(color)
			cur[i].Note = strings.TrimSpace(note)
			cur[i].UpdatedAt = time.Now().UTC()
			break
		}
	}
	s.saveAnnotations(docPath, untitled, cur)
}

func (s *State) deleteAnnotation(docPath string, untitled bool, id string) {
	cur := slices.DeleteFunc(append([]annotations.Entry(nil), s.annots...), func(e annotations.Entry) bool {
		return e.ID == id
	})
	if s.annotFocused.Peek() == id {
		s.annotFocused.Set("")
	}
	s.saveAnnotations(docPath, untitled, cur)
}

func (s *State) clearSelection() {
	s.curSel.Set(mdSelection{})
	s.selAnchor = ui.Element{}
	if s.scrollEl != (ui.Element{}) {
		s.scrollEl.Focus()
	}
}

func (s *State) jumpToAnnotation(e annotations.Entry) {
	s.annotFocused.Set(e.ID)
	if el, ok := s.annotTargets[e.ID]; ok {
		anim := ui.Smooth
		el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center, Animation: &anim})
	}
}

func (s *State) extractSelection(parts []ui.SelectedText) (mdSelection, ui.Element, bool) {
	if len(parts) == 0 {
		return mdSelection{}, ui.Element{}, false
	}
	var quotes []string
	var prefix, suffix, firstPartText string
	var anchor ui.Element
	for i, part := range parts {
		rs := []rune(part.Text)
		a := max(0, min(part.Start, len(rs)))
		b := max(a, min(part.End, len(rs)))
		seg := string(rs[a:b])
		if strings.TrimSpace(seg) == "" {
			continue
		}
		if len(quotes) == 0 {
			pStart := max(0, a-32)
			prefix = string(rs[pStart:a])
			firstPartText = part.Text
			anchor = part.Element
		}
		if i == len(parts)-1 || len(quotes) == 0 {
			sEnd := min(len(rs), b+32)
			suffix = string(rs[b:sEnd])
		}
		quotes = append(quotes, seg)
	}
	if len(quotes) == 0 {
		return mdSelection{}, ui.Element{}, false
	}
	quote := strings.Join(quotes, "\n")
	hint := EstimateSourceOffset(s.Text, firstPartText, quotes[0], prefix)
	return mdSelection{quote: quote, prefix: prefix, suffix: suffix, hint: hint}, anchor, true
}

// EstimateSourceOffset locates the source byte offset of a rendered
// Markdown selection even when the paragraph contains inline syntax
// such as **bold**, *italic*, `code`, or [links](url).
func EstimateSourceOffset(src, partPlain, quote, prefix string) int {
	if src == "" || quote == "" {
		return 0
	}
	md := parser.New(parser.Default | parser.ExtDollarMath)
	md.Set(src)
	bestOff := -1
	bestScore := -1
	for i := range md.Len() {
		b := md.Block(i)
		if b.Kind != parser.Paragraph && b.Kind != parser.Heading {
			continue
		}
		_, plain := flattenInlines(md.Inlines(i))
		if plain == "" {
			continue
		}
		searchFrom := 0
		for {
			rel := strings.Index(plain[searchFrom:], quote)
			if rel < 0 {
				break
			}
			at := searchFrom + rel
			score := 1
			if partPlain != "" && plain == partPlain {
				score += 200
			}
			if prefix != "" && strings.HasSuffix(plain[:at], prefix) {
				score += 100
			} else if tail := suffixRunes(prefix, 8); tail != "" && strings.HasSuffix(plain[:at], tail) {
				score += 40
			}
			if score > bestScore {
				bestScore = score
				bestOff = b.Start + at
			}
			searchFrom = at + len(quote)
			if searchFrom >= len(plain) {
				break
			}
		}
	}
	if bestOff >= 0 {
		return bestOff
	}
	if idx := strings.Index(src, quote); idx >= 0 {
		return idx
	}
	return 0
}

func readerMarkdownTheme(fontSize float32, dark bool, ed *editor.Theme) *markdown.Theme {
	pal := theme.Of()
	th := &markdown.Theme{
		FontSize:            fontSize,
		LineHeight:          1.75,
		CodeLineHeight:      1.45,
		Text:                pal.ReaderText,
		Muted:               pal.Muted,
		Strong:              pal.ReaderStrong,
		StrongWeight:        style.Semibold,
		Link:                pal.ReaderLink,
		Code:                pal.ReaderHeading,
		CodeBlockBackground: pal.CodeBlock,
		CodeSize:            0.875,
		InlineCodeSize:      0.88,
		BlockSpacing:        0.95,
		ItemSpacing:         0.42,
		ListIndent:          1.35,
		QuoteBar:            pal.ReaderQuoteBar,
		QuoteText:           pal.ReaderQuoteText,
		QuoteBarWidth:       3,
		Rule:                pal.Separator,
		Mark:                pal.HighlightYellow,
		Headings: [6]markdown.HeadingStyle{
			{Size: 1.85, Weight: style.Bold, Color: pal.ReaderHeading, Top: 1.5, Bottom: 0.55, Rule: true},
			{Size: 1.42, Weight: style.Semibold, Color: pal.ReaderHeading, Top: 1.45, Bottom: 0.5, Rule: true},
			{Size: 1.2, Weight: style.Semibold, Color: pal.ReaderHeading, Top: 1.25, Bottom: 0.4},
			{Size: 1.06, Weight: style.Semibold, Color: pal.ReaderHeading, Top: 1.1, Bottom: 0.35},
			{Size: 0.96, Weight: style.Semibold, Color: pal.Muted, Top: 1.0, Bottom: 0.3},
			{Size: 0.9, Weight: style.Semibold, Color: pal.Muted, Top: 0.9, Bottom: 0.25},
		},
	}
	if dark && ed != nil {
		cc := &markdown.CodeColors{Text: ed.Text}
		for k, t := range ed.Tokens {
			cc.Tokens[k] = markdown.TokenStyle{Color: t.Color, Italic: t.Italic, Bold: t.Bold}
		}
		th.CodeColors = cc
	}
	return th
}

// flatRun is one leaf text span flattened from parser.Inline nodes.
type flatRun struct {
	text      string
	runeStart int
	runeEnd   int
	bold      bool
	italic    bool
	strike    bool
	code      bool
	linkDest  string
	linkTitle string
}

type annotHit struct {
	entry     annotations.Entry
	runeStart int
	runeEnd   int
}

func flattenInlines(inlines []parser.Inline) ([]flatRun, string) {
	var runs []flatRun
	var plain strings.Builder
	runePos := 0

	type frame struct {
		bold, italic, strike bool
		linkDest, linkTitle  string
	}
	var walk func(from, to int, f frame)
	walk = func(from, to int, f frame) {
		for i := from; i < to; {
			n := inlines[i]
			next := n.Next
			if next <= i {
				next = i + 1
			}
			switch n.Kind {
			case parser.Text:
				if n.Text != "" {
					cnt := utf8.RuneCountInString(n.Text)
					runs = append(runs, flatRun{
						text: n.Text, runeStart: runePos, runeEnd: runePos + cnt,
						bold: f.bold, italic: f.italic, strike: f.strike,
						linkDest: f.linkDest, linkTitle: f.linkTitle,
					})
					plain.WriteString(n.Text)
					runePos += cnt
				}
			case parser.SoftBreak:
				runs = append(runs, flatRun{
					text: " ", runeStart: runePos, runeEnd: runePos + 1,
					bold: f.bold, italic: f.italic, strike: f.strike,
					linkDest: f.linkDest, linkTitle: f.linkTitle,
				})
				plain.WriteByte(' ')
				runePos++
			case parser.LineBreak:
				runs = append(runs, flatRun{
					text: "\n", runeStart: runePos, runeEnd: runePos + 1,
					bold: f.bold, italic: f.italic, strike: f.strike,
					linkDest: f.linkDest, linkTitle: f.linkTitle,
				})
				plain.WriteByte('\n')
				runePos++
			case parser.Code:
				if n.Text != "" {
					cnt := utf8.RuneCountInString(n.Text)
					runs = append(runs, flatRun{
						text: n.Text, runeStart: runePos, runeEnd: runePos + cnt,
						bold: f.bold, italic: f.italic, strike: f.strike, code: true,
						linkDest: f.linkDest, linkTitle: f.linkTitle,
					})
					plain.WriteString(n.Text)
					runePos += cnt
				}
			case parser.Emphasis:
				nf := f
				nf.italic = true
				walk(i+1, next, nf)
			case parser.Strong:
				nf := f
				nf.bold = true
				walk(i+1, next, nf)
			case parser.Strikethrough:
				nf := f
				nf.strike = true
				walk(i+1, next, nf)
			case parser.Link:
				nf := f
				nf.linkDest, nf.linkTitle = n.Dest, n.Title
				walk(i+1, next, nf)
			case parser.Mention, parser.Reference:
				if n.Text != "" {
					cnt := utf8.RuneCountInString(n.Text)
					runs = append(runs, flatRun{
						text: n.Text, runeStart: runePos, runeEnd: runePos + cnt,
						bold: f.bold, italic: f.italic, strike: f.strike,
						linkDest: f.linkDest, linkTitle: f.linkTitle,
					})
					plain.WriteString(n.Text)
					runePos += cnt
				}
			case parser.FootnoteRef:
				label := "[" + n.Text + "]"
				cnt := utf8.RuneCountInString(label)
				runs = append(runs, flatRun{
					text: label, runeStart: runePos, runeEnd: runePos + cnt,
					bold: f.bold, italic: f.italic, strike: f.strike,
				})
				plain.WriteString(label)
				runePos += cnt
			default:
				if i+1 < next {
					walk(i+1, next, f)
				}
			}
			i = next
		}
	}
	walk(0, len(inlines), frame{})
	return runs, plain.String()
}

type annotableBlock struct {
	idx   int
	start int
	plain string
}

func blockEligibleForAnnotation(md *parser.Document, i int) bool {
	b := md.Block(i)
	if b.Kind != parser.Paragraph && b.Kind != parser.Heading {
		return false
	}
	inlines := md.Inlines(i)
	if len(inlines) == 0 {
		return false
	}
	for _, in := range inlines {
		if in.Kind == parser.Math || in.Kind == parser.Image || in.Kind == parser.HTML {
			return false
		}
	}
	return true
}

// ResolveDocumentAnnotations anchors every Markdown annotation entry to
// at most one unique best-matching location across the entire document
// (using prefix, suffix, and source offset proximity), so highlighting a
// common word like "Go" never illuminates unrelated occurrences elsewhere.
func ResolveDocumentAnnotations(md *parser.Document, entries []annotations.Entry) map[int][]annotHit {
	if md == nil || len(entries) == 0 {
		return nil
	}
	var blocks []annotableBlock
	for i := range md.Len() {
		if !blockEligibleForAnnotation(md, i) {
			continue
		}
		_, plain := flattenInlines(md.Inlines(i))
		if plain != "" {
			blocks = append(blocks, annotableBlock{idx: i, start: md.Block(i).Start, plain: plain})
		}
	}
	if len(blocks) == 0 {
		return nil
	}
	resolved := map[int][]annotHit{}
	for _, e := range entries {
		if e.Kind != annotations.KindMarkdown || strings.TrimSpace(e.Quote) == "" {
			continue
		}
		if !strings.Contains(e.Quote, "\n") {
			if bi, rStart, rEnd, ok := findBestOccurrence(blocks, e.Quote, e.Prefix, e.Suffix, e.BlockHint); ok {
				resolved[blocks[bi].idx] = append(resolved[blocks[bi].idx], annotHit{entry: e, runeStart: rStart, runeEnd: rEnd})
			}
			continue
		}
		// Multi-paragraph highlight: anchor the first non-empty line, then
		// match subsequent lines strictly in consecutive following blocks.
		var lines []string
		for _, ln := range strings.Split(e.Quote, "\n") {
			if t := strings.TrimSpace(ln); t != "" {
				lines = append(lines, t)
			}
		}
		if len(lines) == 0 {
			continue
		}
		startBI, rStart, rEnd, ok := findBestOccurrence(blocks, lines[0], e.Prefix, "", e.BlockHint)
		if !ok {
			continue
		}
		resolved[blocks[startBI].idx] = append(resolved[blocks[startBI].idx], annotHit{entry: e, runeStart: rStart, runeEnd: rEnd})
		curBI := startBI + 1
		for li := 1; li < len(lines) && curBI < len(blocks); li++ {
			suf := ""
			if li == len(lines)-1 {
				suf = e.Suffix
			}
			// Look ahead at most 3 eligible blocks for the next selected line.
			windowEnd := min(len(blocks), curBI+3)
			if relBI, rs, re, found := findBestOccurrence(blocks[curBI:windowEnd], lines[li], "", suf, blocks[curBI].start); found {
				absBI := curBI + relBI
				resolved[blocks[absBI].idx] = append(resolved[blocks[absBI].idx], annotHit{entry: e, runeStart: rs, runeEnd: re})
				curBI = absBI + 1
			}
		}
	}
	return resolved
}

func findBestOccurrence(blocks []annotableBlock, quote, prefix, suffix string, hint int) (blockPos, rStart, rEnd int, ok bool) {
	if quote == "" {
		return 0, 0, 0, false
	}
	bestBlock := -1
	bestByte := -1
	bestScore := -1
	bestDist := int(^uint(0) >> 1)
	for bi, blk := range blocks {
		searchFrom := 0
		for {
			rel := strings.Index(blk.plain[searchFrom:], quote)
			if rel < 0 {
				break
			}
			at := searchFrom + rel
			score := 1
			if prefix != "" {
				if strings.HasSuffix(blk.plain[:at], prefix) {
					score += 100
				} else if tail := suffixRunes(prefix, 8); tail != "" && strings.HasSuffix(blk.plain[:at], tail) {
					score += 40
				}
			}
			after := blk.plain[at+len(quote):]
			if suffix != "" {
				if strings.HasPrefix(after, suffix) {
					score += 100
				} else if head := prefixRunes(suffix, 8); head != "" && strings.HasPrefix(after, head) {
					score += 40
				}
			}
			dist := absInt(blk.start + at - hint)
			switch {
			case dist == 0:
				score += 80
			case dist < 32:
				score += 60
			case dist < 160:
				score += 30
			case dist < 600:
				score += 10
			}
			if score > bestScore || (score == bestScore && dist < bestDist) {
				bestScore = score
				bestDist = dist
				bestBlock = bi
				bestByte = at
			}
			searchFrom = at + len(quote)
			if searchFrom >= len(blk.plain) {
				break
			}
		}
	}
	if bestBlock < 0 {
		return 0, 0, 0, false
	}
	rs := utf8.RuneCountInString(blocks[bestBlock].plain[:bestByte])
	re := rs + utf8.RuneCountInString(quote)
	return bestBlock, rs, re, true
}

func prefixRunes(s string, n int) string {
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	return string(rs[:n])
}

func suffixRunes(s string, n int) string {
	rs := []rune(s)
	if len(rs) <= n {
		return s
	}
	return string(rs[len(rs)-n:])
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func sliceRunes(s string, from, to int) string {
	i, r := 0, 0
	a, b := len(s), len(s)
	for i < len(s) {
		if r == from {
			a = i
		}
		if r == to {
			b = i
			break
		}
		_, w := utf8.DecodeRuneInString(s[i:])
		i += w
		r++
	}
	if from >= r {
		return ""
	}
	return s[a:max(a, b)]
}

func (s *State) hitsForBlock(md *parser.Document, i int) []annotHit {
	rev := s.annotsRev.Peek()
	src := md.Source()
	if s.resolvedDoc != md || s.resolvedSrc != src || s.resolvedRev != rev {
		s.resolvedHits = ResolveDocumentAnnotations(md, s.annots)
		s.resolvedDoc = md
		s.resolvedSrc = src
		s.resolvedRev = rev
	}
	return s.resolvedHits[i]
}

func (s *State) renderAnnotatedBlock(docPath string, untitled bool, host Host, md *parser.Document, i int) bool {
	hits := s.hitsForBlock(md, i)
	if len(hits) == 0 {
		return false
	}
	b := md.Block(i)
	runs, _ := flattenInlines(md.Inlines(i))
	if len(runs) == 0 {
		return false
	}

	pal := theme.Of()
	fontSize := s.readerFontSize(host)
	// Match mygo/ui/markdown's native content() styles exactly: outer
	// block box already supplies vertical spacing (r.top), and BlockQuote
	// supplies QuoteText via inherited TextColor. Do NOT add extra margins
	// or override paragraph TextColor, so highlighting never shifts layout.
	var paraStyle style.Attr
	var showRule bool
	baseColor := pal.ReaderText
	for p := b.Parent; p > 0; {
		pb := md.Block(p)
		if pb.Kind == parser.Quote {
			baseColor = pal.ReaderQuoteText
			break
		}
		p = pb.Parent
	}
	if b.Kind == parser.Heading {
		lvl := max(1, min(b.Level, 6))
		hs := readerMarkdownTheme(fontSize, false, nil).Headings[lvl-1]
		baseColor = hs.Color
		paraStyle = style.Of(
			style.FontSize(fontSize*hs.Size),
			style.FontWeight(hs.Weight),
			style.TextColor(hs.Color),
			style.Balance(true),
		)
		showRule = hs.Rule
	} else {
		paraStyle = style.Pretty(true)
	}

	cuts := make([]int, 0, len(runs)*2+len(hits)*2)
	for _, r := range runs {
		cuts = append(cuts, r.runeStart, r.runeEnd)
	}
	for _, h := range hits {
		cuts = append(cuts, h.runeStart, h.runeEnd)
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)

	hitIDs := make([]string, len(hits))
	for hi, h := range hits {
		hitIDs[hi] = h.entry.ID
	}

	// Stable outer wrapper stays mounted when annotFocused changes, so
	// ScrollIntoView always targets a live element and clicking a note
	// never rebuilds the entire Markdown document.
	wrapper := ui.Box().Style(style.Width(style.Fill))
	wrapper.Children(func() {
		ui.DynamicOn(func() string {
			f := s.annotFocused.Get()
			if f != "" && slices.Contains(hitIDs, f) {
				return f
			}
			return ""
		}, func(focusedID string) {
			renderText := func() ui.Element {
				rt := ui.RichText(func() {
					for ci := 0; ci+1 < len(cuts); ci++ {
						from, to := cuts[ci], cuts[ci+1]
						if from >= to {
							continue
						}
						var run *flatRun
						for ri := range runs {
							if runs[ri].runeStart <= from && to <= runs[ri].runeEnd {
								run = &runs[ri]
								break
							}
						}
						if run == nil {
							continue
						}
						seg := sliceRunes(run.text, from-run.runeStart, to-run.runeStart)
						if seg == "" {
							continue
						}
						var hit *annotHit
						for hi := range hits {
							if hits[hi].runeStart <= from && to <= hits[hi].runeEnd {
								hit = &hits[hi]
							}
						}
						var attrs []style.Attr
						if run.bold {
							attrs = append(attrs, style.FontWeight(style.Semibold), style.TextColor(pal.ReaderStrong))
						}
						if run.italic {
							attrs = append(attrs, style.Italic(true))
						}
						if run.strike {
							attrs = append(attrs, style.Strikethrough(true))
						}
						if run.code {
							attrs = append(attrs, style.Font("monospace"), style.FontSize(fontSize*0.88), style.Background(pal.CodeBlock), style.Radius(3))
						}
						if run.linkDest != "" {
							attrs = append(attrs, style.TextColor(pal.ReaderLink), style.Cursor(style.CursorPointer))
						}
						if hit != nil {
							fill := annotui.Fill(hit.entry.Color)
							dot := annotui.Dot(hit.entry.Color)
							focused := focusedID != "" && focusedID == hit.entry.ID
							thick := float32(1.8)
							if focused {
								thick = 2.4
							} else if hit.entry.Note != "" {
								thick = 2.1
							}
							// mygo's RichText styles any clickable span with linkSpan
							// (Accent text color) unless TextColor is explicitly set.
							if !run.bold && run.linkDest == "" {
								attrs = append(attrs, style.TextColor(baseColor))
							}
							attrs = append(attrs,
								style.Background(fill), style.Radius(2), style.Cursor(style.CursorPointer),
								style.Underline(true), style.DecorationColor(dot),
								style.DecorationThickness(thick), style.UnderlineOffset(2),
							)
						}
						el := ui.Spans([]ui.Span{{Text: seg, Style: style.Of(attrs...)}})
						if hit != nil {
							entry := hit.entry
							tip := annotui.ColorLabel(entry.Color)
							if entry.Note != "" {
								tip = entry.Note
							}
							el.Tooltip(tip)
							el.OnClick(func() {
								s.clearSelection()
								s.annotFocused.Set(entry.ID)
								s.annotEditor.Set(annotui.NewEditorState(entry.ID, entry.Quote, entry.Color, entry.Note))
							})
						} else if run.linkDest != "" {
							dest := run.linkDest
							el.OnClick(func() { s.OpenLink(docPath, untitled, dest, host) })
							el.ContextMenu(func(m *ui.Menu) { s.LinkMenu(m, docPath, untitled, dest, host) })
						}
					}
				}).Style(paraStyle, style.Width(style.Fill))
				if b.Kind == parser.Heading {
					rt.Role(ui.RoleHeading).Level(b.Level)
				}
				return rt
			}
			if showRule {
				ui.Column().Style(style.Width(style.Fill), style.Gap(fontSize*0.3)).Children(func() {
					renderText()
					ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Background(pal.Separator))
				})
			} else {
				renderText()
			}
		})
	})

	for _, id := range hitIDs {
		entryID := id
		s.annotTargets[entryID] = wrapper
		ui.OnCleanup(func() {
			if s.annotTargets[entryID] == wrapper {
				delete(s.annotTargets, entryID)
			}
		})
	}
	return true
}

// floatingSelectionBar positions the highlighter/translate pill directly
// above (or below when near the top) the selected paragraph so actions stay
// right next to the user's pointer.
func (s *State) floatingSelectionBar(container ui.Element, docPath string, untitled bool, host Host) {
	ui.Dynamic(func() {
		sel := s.curSel.Get()
		if sel.quote == "" {
			return
		}
		_ = s.Scroll.Y()
		var onTranslate func()
		if host.Translate != nil {
			onTranslate = func() {
				ctxText := strings.TrimSpace(sel.prefix + sel.quote + sel.suffix)
				host.Translate(sel.quote, ctxText, func(note string) {
					s.addAnnotation(docPath, untitled, sel, annotations.Blue, note)
					s.clearSelection()
				})
			}
		}
		// Compute position relative to the reader container from the selected
		// paragraph's window bounds.
		cb := container.Bounds()
		ab := s.selAnchor.Bounds()
		barW := float32(280)
		left := (cb.W - barW) / 2
		top := float32(12)
		if cb.W > 0 && ab.W > 0 {
			centerX := (ab.X - cb.X) + ab.W/2
			left = max(10, min(cb.W-barW-10, centerX-barW/2))
			localTop := ab.Y - cb.Y
			if localTop >= 44 {
				top = min(cb.H-44, localTop-36)
			} else {
				top = min(cb.H-44, max(8, localTop+ab.H+6))
			}
		}
		ui.Box().Style(
			style.Position(style.Absolute),
			style.Left(max(8, left)),
			style.Top(max(8, top)),
			style.Shadow(style.BoxShadow{X: 0, Y: 4, Blur: 14, Spread: 0, Color: theme.Shade(.24)}),
		).Children(func() {
			annotui.SelectionBar(
				func(color annotations.Color) {
					s.addAnnotation(docPath, untitled, sel, color, "")
					s.clearSelection()
				},
				func() {
					s.pendingSel = sel
					s.annotEditor.Set(annotui.NewEditorState("", sel.quote, annotations.Yellow, ""))
				},
				onTranslate,
				func() {
					if host.WriteClipboard != nil {
						host.WriteClipboard(sel.quote)
					}
				},
			)
		})
	})
}

func (s *State) readerToolbar(host Host) {
	pal := theme.Of()
	setPrefs := func(sz float32, wide bool) {
		if host.SetReaderPrefs != nil {
			host.SetReaderPrefs(sz, wide)
		}
	}
	ui.Row().Style(
		style.Width(style.Fill), style.Height(30), style.Padding(0, 12), style.Gap(6), style.Align(style.Center),
		style.Background(pal.Editor), style.BorderColor(pal.Separator), style.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		minusBtn := ui.ButtonBase().Label(locales.ReaderSmallerFont()).Tooltip(locales.ReaderSmallerFont()).KeepFocus().Style(
			style.Height(22), style.Padding(0, 6), style.Radius(4), style.Align(style.Center),
			style.Hover(style.Background(pal.Pill)),
		)
		minusBtn.Children(func() {
			ui.Text("A-").Style(style.FontSize(widget.FontSize(11)), style.FontWeight(style.Medium), style.TextColor(pal.Muted), style.SingleLine(true))
		})
		minusBtn.OnClick(func() {
			cur := s.readerFontSize(host)
			if cur > minReaderFontSize {
				setPrefs(max(minReaderFontSize, cur-1), s.readerWide(host))
			}
		})

		resetBtn := ui.ButtonBase().Label(locales.ReaderResetFont()).Tooltip(locales.ReaderResetFont()).KeepFocus().Style(
			style.Height(22), style.Padding(0, 5), style.Radius(4), style.Align(style.Center),
			style.Hover(style.Background(pal.Pill)),
		)
		resetBtn.Children(func() {
			ui.Text(func() string {
				if host.Track != nil {
					host.Track()
				}
				return strings.TrimSuffix(strings.TrimSuffix(
					fmt.Sprintf("%.1f", s.readerFontSize(host)), "0"), ".") + "pt"
			}).Style(style.FontSize(widget.FontSize(11)), style.TextColor(pal.Muted), style.SingleLine(true))
		})
		resetBtn.OnClick(func() { setPrefs(defaultReaderFontSize, s.readerWide(host)) })

		plusBtn := ui.ButtonBase().Label(locales.ReaderLargerFont()).Tooltip(locales.ReaderLargerFont()).KeepFocus().Style(
			style.Height(22), style.Padding(0, 6), style.Radius(4), style.Align(style.Center),
			style.Hover(style.Background(pal.Pill)),
		)
		plusBtn.Children(func() {
			ui.Text("A+").Style(style.FontSize(widget.FontSize(11)), style.FontWeight(style.Medium), style.TextColor(pal.Muted), style.SingleLine(true))
		})
		plusBtn.OnClick(func() {
			cur := s.readerFontSize(host)
			if cur < maxReaderFontSize {
				setPrefs(min(maxReaderFontSize, cur+1), s.readerWide(host))
			}
		})

		ui.Box().Style(style.Width(1), style.Height(14), style.Margin(0, 2), style.Background(pal.Separator))

		widthBtn := ui.ButtonBase().Label(locales.ReaderWideLayout()).KeepFocus().Style(
			style.Height(22), style.Padding(0, 7), style.Radius(4), style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				if host.Track != nil {
					host.Track()
				}
				if s.readerWide(host) {
					return style.Background(pal.SelectedRow)
				}
				return style.Hover(style.Background(pal.Pill))
			}),
		)
		widthBtn.Children(func() {
			ui.Text(func() string {
				if host.Track != nil {
					host.Track()
				}
				if s.readerWide(host) {
					return locales.ReaderComfortLayout()
				}
				return locales.ReaderWideLayout()
			}).Style(style.FontSize(widget.FontSize(11)), style.TextColor(pal.Muted), style.SingleLine(true))
		})
		widthBtn.OnClick(func() { setPrefs(s.readerFontSize(host), !s.readerWide(host)) })

		ui.Box().Style(style.Grow(1))

		sideBtn := ui.ButtonBase().Label(locales.AnnotTitle()).Tooltip(locales.AnnotTitle()).KeepFocus().Style(
			style.Height(22), style.Padding(0, 8), style.Gap(5), style.Radius(4), style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				if s.annotSidebar.Get() {
					return style.Background(pal.SelectedRow)
				}
				return style.Hover(style.Background(pal.Pill))
			}),
		)
		sideBtn.Children(func() {
			glyph.Draw(glyph.GitOpen, 12, pal.Muted)
			ui.Text(locales.AnnotTitle()).Style(style.FontSize(widget.FontSize(11)), style.TextColor(pal.Text), style.SingleLine(true))
			ui.Dynamic(func() {
				_ = s.annotsRev.Get()
				if n := len(s.annots); n > 0 {
					ui.Box().Style(style.Padding(0, 5), style.Radius(8), style.Background(pal.Pill)).Children(func() {
						ui.Textf("%d", n).Style(style.FontSize(widget.FontSize(10)), style.TextColor(pal.Muted), style.SingleLine(true))
					})
				}
			})
		})
		sideBtn.OnClick(func() { s.annotSidebar.Set(!s.annotSidebar.Peek()) })
	})
}
