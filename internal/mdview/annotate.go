// INPUT: Markdown 解析块、本机批注列表（internal/annotations）与共享批注界面（internal/annotui）。
// OUTPUT: 阅读排版主题、选区提取与批注匹配、带多色荧光笔高亮的段落/标题渲染以及批注增删改跳转逻辑。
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
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

const (
	defaultReaderFontSize float32 = 15.5
	minReaderFontSize     float32 = 13
	maxReaderFontSize     float32 = 22
	comfortReaderWidth    float32 = 740
	wideReaderWidth       float32 = 980
)

type mdSelection struct {
	quote  string
	prefix string
	suffix string
	hint   int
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
}

func (s *State) saveAnnotations(docPath string, untitled bool, entries []annotations.Entry) {
	annotations.SortEntries(entries)
	s.annots = entries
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

func (s *State) jumpToAnnotation(e annotations.Entry) {
	s.annotFocused.Set(e.ID)
	if el, ok := s.annotTargets[e.ID]; ok {
		anim := ui.Smooth
		el.ScrollIntoView(ui.ScrollIntoViewOptions{Align: style.Center, Animation: &anim})
	}
}

func (s *State) extractSelection(parts []ui.SelectedText) (mdSelection, bool) {
	if len(parts) == 0 {
		return mdSelection{}, false
	}
	var quotes []string
	var prefix, suffix string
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
		}
		if i == len(parts)-1 || len(quotes) == 0 {
			sEnd := min(len(rs), b+32)
			suffix = string(rs[b:sEnd])
		}
		quotes = append(quotes, seg)
	}
	if len(quotes) == 0 {
		return mdSelection{}, false
	}
	quote := strings.Join(quotes, "\n")
	hint := estimateSourceOffset(s.Text, quotes[0], prefix)
	return mdSelection{quote: quote, prefix: prefix, suffix: suffix, hint: hint}, true
}

func estimateSourceOffset(src, quote, prefix string) int {
	if src == "" || quote == "" {
		return 0
	}
	if prefix != "" {
		if idx := strings.Index(src, prefix+quote); idx >= 0 {
			return idx + len(prefix)
		}
	}
	if idx := strings.Index(src, quote); idx >= 0 {
		return idx
	}
	return 0
}

func readerMarkdownTheme(fontSize float32, dark bool, ed *editor.Theme) *markdown.Theme {
	pal := theme.Of()
	th := &markdown.Theme{
		FontSize:       fontSize,
		LineHeight:     1.75,
		CodeLineHeight: 1.45,
		Text:           pal.ReaderText,
		Muted:          pal.Muted,
		Strong:         pal.ReaderHeading,
		StrongWeight:   style.Semibold,
		Link:           style.Palette.Accent,
		Code:           pal.ReaderHeading,
		CodeSize:       0.875,
		InlineCodeSize: 0.88,
		BlockSpacing:   1.1,
		ItemSpacing:    0.38,
		ListIndent:     1.7,
		QuoteBar:       pal.ReaderQuoteBar,
		QuoteText:      pal.ReaderQuoteText,
		QuoteBarWidth:  3,
		Rule:           pal.Separator,
		Mark:           pal.HighlightYellow,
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
		th.Link = ed.TokenColor(editor.TokenLink)
		th.CodeColors = cc
		th.CodeBlockBackground = theme.Dark.CodeBlock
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

func matchBlockAnnotations(plain string, blockStart int, entries []annotations.Entry) []annotHit {
	if plain == "" || len(entries) == 0 {
		return nil
	}
	var hits []annotHit
	for _, e := range entries {
		if e.Kind != annotations.KindMarkdown || strings.TrimSpace(e.Quote) == "" {
			continue
		}
		if rStart, rEnd, ok := findQuoteRange(plain, blockStart, e.Quote, e.Prefix, e.Suffix, e.BlockHint); ok {
			hits = append(hits, annotHit{entry: e, runeStart: rStart, runeEnd: rEnd})
			continue
		}
		// Multi-paragraph highlight: match each paragraph line against this block.
		if strings.Contains(e.Quote, "\n") {
			for _, line := range strings.Split(e.Quote, "\n") {
				line = strings.TrimSpace(line)
				if utf8.RuneCountInString(line) < 2 {
					continue
				}
				if rStart, rEnd, ok := findQuoteRange(plain, blockStart, line, "", "", e.BlockHint); ok {
					hits = append(hits, annotHit{entry: e, runeStart: rStart, runeEnd: rEnd})
					break
				}
			}
		}
	}
	return hits
}

func findQuoteRange(plain string, blockStart int, quote, prefix, suffix string, hint int) (int, int, bool) {
	if quote == "" {
		return 0, 0, false
	}
	bestByte := -1
	bestScore := -1
	searchFrom := 0
	for {
		rel := strings.Index(plain[searchFrom:], quote)
		if rel < 0 {
			break
		}
		at := searchFrom + rel
		score := 1
		if prefix != "" && strings.HasSuffix(plain[:at], prefix) {
			score += 10
		} else if prefix != "" && len(prefix) > 8 && strings.HasSuffix(plain[:at], prefix[len(prefix)-8:]) {
			score += 5
		}
		after := plain[at+len(quote):]
		if suffix != "" && strings.HasPrefix(after, suffix) {
			score += 10
		} else if suffix != "" && len(suffix) > 8 && strings.HasPrefix(after, suffix[:8]) {
			score += 5
		}
		if hint > 0 && blockStart >= 0 {
			dist := absInt(blockStart + at - hint)
			if dist < 200 {
				score += 4
			}
		}
		if score > bestScore {
			bestScore = score
			bestByte = at
		}
		searchFrom = at + len(quote)
		if searchFrom >= len(plain) {
			break
		}
	}
	if bestByte < 0 {
		return 0, 0, false
	}
	rStart := utf8.RuneCountInString(plain[:bestByte])
	rEnd := rStart + utf8.RuneCountInString(quote)
	return rStart, rEnd, true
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

func (s *State) renderAnnotatedBlock(docPath string, untitled bool, host Host, md *parser.Document, i int) bool {
	entries := s.annots
	if len(entries) == 0 {
		return false
	}
	b := md.Block(i)
	if b.Kind != parser.Paragraph && b.Kind != parser.Heading {
		return false
	}
	inlines := md.Inlines(i)
	if len(inlines) == 0 {
		return false
	}
	// Let blocks containing inline math or images stay on the native renderer.
	for _, in := range inlines {
		if in.Kind == parser.Math || in.Kind == parser.Image || in.Kind == parser.HTML {
			return false
		}
	}
	runs, plain := flattenInlines(inlines)
	hits := matchBlockAnnotations(plain, b.Start, entries)
	if len(hits) == 0 {
		return false
	}

	pal := theme.Of()
	fontSize := s.fontSize.Peek()
	var paraStyle style.Attr
	var showRule bool
	if b.Kind == parser.Heading {
		lvl := max(1, min(b.Level, 6))
		hs := readerMarkdownTheme(fontSize, false, nil).Headings[lvl-1]
		paraStyle = style.Of(
			style.FontSize(fontSize*hs.Size),
			style.FontWeight(hs.Weight),
			style.TextColor(hs.Color),
			style.LineHeight(1.35),
			style.Margin(fontSize*hs.Top, 0, fontSize*hs.Bottom, 0),
		)
		showRule = hs.Rule
	} else {
		paraStyle = style.Of(
			style.FontSize(fontSize),
			style.LineHeight(1.75),
			style.TextColor(pal.ReaderText),
			style.Margin(0, 0, fontSize*1.1, 0),
		)
	}

	// Collect all cut points across leaf runs and annotation boundaries.
	cuts := make([]int, 0, len(runs)*2+len(hits)*2)
	for _, r := range runs {
		cuts = append(cuts, r.runeStart, r.runeEnd)
	}
	for _, h := range hits {
		cuts = append(cuts, h.runeStart, h.runeEnd)
	}
	slices.Sort(cuts)
	cuts = slices.Compact(cuts)

	focusedID := s.annotFocused.Peek()

	renderText := func() ui.Element {
		return ui.RichText(func() {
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
					attrs = append(attrs, style.FontWeight(style.Semibold), style.TextColor(pal.ReaderHeading))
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
					attrs = append(attrs, style.TextColor(style.Palette.Accent), style.Cursor(style.CursorPointer))
				}
				if hit != nil {
					fill := annotui.Fill(hit.entry.Color)
					if focusedID != "" && focusedID == hit.entry.ID {
						fill = annotui.Dot(hit.entry.Color).Alpha(0.42)
					}
					attrs = append(attrs, style.Background(fill), style.Radius(3), style.Cursor(style.CursorPointer))
					if hit.entry.Note != "" {
						attrs = append(attrs, style.Underline(true))
					}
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
	}

	var target ui.Element
	if showRule {
		ui.Column().Style(style.Width(style.Fill)).Children(func() {
			target = renderText()
			ui.Box().Style(style.Width(style.Fill), style.Height(1), style.Margin(0, 0, fontSize*0.5, 0), style.Background(pal.Separator))
		})
	} else {
		target = renderText()
	}
	for _, h := range hits {
		id := h.entry.ID
		s.annotTargets[id] = target
		ui.OnCleanup(func() {
			if s.annotTargets[id] == target {
				delete(s.annotTargets, id)
			}
		})
	}
	return true
}

func (s *State) readerToolbar(docPath string, untitled bool, host Host) {
	pal := theme.Of()
	ui.Row().Style(
		style.Width(style.Fill), style.Height(34), style.Padding(0, 12), style.Gap(6), style.Align(style.Center),
		style.Background(pal.Editor), style.BorderColor(pal.Separator), style.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		// Font size controls
		minusBtn := ui.ButtonBase().Label(locales.ReaderSmallerFont()).Tooltip(locales.ReaderSmallerFont()).KeepFocus().Style(
			style.Height(22), style.Padding(0, 6), style.Radius(4), style.Align(style.Center),
			style.Hover(style.Background(pal.Pill)),
		)
		minusBtn.Children(func() {
			ui.Text("A-").Style(style.FontSize(widget.FontSize(11)), style.FontWeight(style.Medium), style.TextColor(pal.Muted), style.SingleLine(true))
		})
		minusBtn.OnClick(func() {
			if cur := s.fontSize.Peek(); cur > minReaderFontSize {
				s.fontSize.Set(max(minReaderFontSize, cur-1))
			}
		})

		resetBtn := ui.ButtonBase().Label(locales.ReaderResetFont()).Tooltip(locales.ReaderResetFont()).KeepFocus().Style(
			style.Height(22), style.Padding(0, 5), style.Radius(4), style.Align(style.Center),
			style.Hover(style.Background(pal.Pill)),
		)
		resetBtn.Children(func() {
			ui.Text(func() string {
				return strings.TrimSuffix(strings.TrimSuffix(
					fmt.Sprintf("%.1f", s.fontSize.Get()), "0"), ".") + "pt"
			}).Style(style.FontSize(widget.FontSize(11)), style.TextColor(pal.Muted), style.SingleLine(true))
		})
		resetBtn.OnClick(func() { s.fontSize.Set(defaultReaderFontSize) })

		plusBtn := ui.ButtonBase().Label(locales.ReaderLargerFont()).Tooltip(locales.ReaderLargerFont()).KeepFocus().Style(
			style.Height(22), style.Padding(0, 6), style.Radius(4), style.Align(style.Center),
			style.Hover(style.Background(pal.Pill)),
		)
		plusBtn.Children(func() {
			ui.Text("A+").Style(style.FontSize(widget.FontSize(11)), style.FontWeight(style.Medium), style.TextColor(pal.Muted), style.SingleLine(true))
		})
		plusBtn.OnClick(func() {
			if cur := s.fontSize.Peek(); cur < maxReaderFontSize {
				s.fontSize.Set(min(maxReaderFontSize, cur+1))
			}
		})

		ui.Box().Style(style.Width(1), style.Height(14), style.Margin(0, 2), style.Background(pal.Separator))

		// Reading width toggle
		widthBtn := ui.ButtonBase().Label(locales.ReaderWideLayout()).KeepFocus().Style(
			style.Height(22), style.Padding(0, 7), style.Radius(4), style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				if s.wide.Get() {
					return style.Background(pal.SelectedRow)
				}
				return style.Hover(style.Background(pal.Pill))
			}),
		)
		widthBtn.Children(func() {
			ui.Text(func() string {
				if s.wide.Get() {
					return locales.ReaderComfortLayout()
				}
				return locales.ReaderWideLayout()
			}).Style(style.FontSize(widget.FontSize(11)), style.TextColor(pal.Muted), style.SingleLine(true))
		})
		widthBtn.OnClick(func() { s.wide.Set(!s.wide.Peek()) })

		ui.Box().Style(style.Grow(1))

		// Contextual highlighter bar appears automatically once text is selected.
		ui.DynamicOn(s.curSel.Get, func(sel mdSelection) {
			if sel.quote == "" {
				return
			}
			annotui.SelectionBar(
				func(color annotations.Color) {
					s.addAnnotation(docPath, untitled, sel, color, "")
					s.curSel.Set(mdSelection{})
				},
				func() {
					s.pendingSel = sel
					s.annotEditor.Set(annotui.NewEditorState("", sel.quote, annotations.Yellow, ""))
				},
				func() {
					if host.WriteClipboard != nil {
						host.WriteClipboard(sel.quote)
					}
				},
			)
		})

		ui.Box().Style(style.Grow(1))

		// Toggle annotations sidebar button
		sideBtn := ui.ButtonBase().Label(locales.AnnotTitle()).Tooltip(locales.AnnotTitle()).KeepFocus().Style(
			style.Height(24), style.Padding(0, 8), style.Gap(5), style.Radius(4), style.Align(style.Center),
			style.Dynamic(func() style.Attr {
				if s.annotSidebar.Get() {
					return style.Background(pal.SelectedRow)
				}
				return style.Hover(style.Background(pal.Pill))
			}),
		)
		sideBtn.Children(func() {
			ui.Box().Style(style.Width(8), style.Height(8), style.Radius(4), style.Background(pal.HighlightYellowDot))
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
