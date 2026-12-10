// INPUT: lsp hover 与定义结果。
// OUTPUT: IntelliJ Quick Documentation 式的悬浮文档（声明代码、正文、分节表）、定义预览、Cmd 悬停链接，以及光标处的 Quick Definition（Cmd+Y）与 Parameter Info（Cmd+P）。
// POS: 代码悬浮提示的唯一实现。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"

	"revtrail/internal/glyph"
	"revtrail/internal/langserver"
	"revtrail/internal/lsp"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

// hoverState follows language server hover requests: only the latest one
// shows, and while Cmd is held a hover is a link to the definition,
// underlaid in the text, with the definition's code in the card.
type hoverState struct {
	seq    uint64
	cancel context.CancelFunc
	// card and cardCancel follow the caret's cards (Quick Definition,
	// Parameter Info) apart from the pointer's hovers, which Cmd held
	// for their keys asks for: a pointer's hover asked before the card
	// does not take its place.
	card       uint64
	cardCancel context.CancelFunc
	// cardEd shows the caret's card, asked for with the caret at cardAt
	// and shown from cardStart to cardEnd: the card goes once the caret
	// moves, as IntelliJ's do.
	cardEd                     *editor.State
	cardAt, cardStart, cardEnd int
	cmd                        bool          // Cmd held, as the last frame saw
	link                       *editor.State // the editor showing a link
	cache                      map[hoverKey]hoverResult
	epoch                      uint64
	// definition and body are the Markdown options of a hover's
	// declaration and of its text (hoverMarkdown).
	definition, body markdown.Options
}

type hoverKey struct {
	path    string
	version uint64
	offset  int
	cmd     bool
}

type hoverResult struct {
	start, end int
	markdown   string
	location   *hoverLocation
	at         time.Time
}

type hoverLocation struct {
	path string
	line int
}

const hoverCacheTTL = 10 * time.Second
const hoverCacheLimit = 128

func (a *App) invalidateHover() {
	a.hover.epoch++
	a.hover.seq++
	a.hover.card++
	a.hover.cardEd = nil
	if a.hover.cancel != nil {
		a.hover.cancel()
		a.hover.cancel = nil
	}
	if a.hover.cardCancel != nil {
		a.hover.cardCancel()
		a.hover.cardCancel = nil
	}
	a.hover.cache = nil
	a.hideLink()
}

func (a *App) showHover(st *editor.State, cmd bool, r hoverResult) {
	if cmd {
		if !a.hover.cmd {
			return
		}
		a.hideLink()
		st.TextBackgrounds = []editor.TextBackground{{Start: r.start, End: r.end, Color: a.colors().Link}}
		a.hover.link = st
	}
	st.ShowHover(r.start, r.end, "", func() { a.hoverContent(r.markdown, r.location) })
}

// hoverAt answers an editor's hover request: with the symbol's
// documentation from a language server, or with Cmd held its definition.
// It does not query servers in an untrusted workspace.
func (a *App) hoverAt(d *doc, st *editor.State, r editor.HoverRequest) {
	m := a.serverFor(d.path)
	if m == nil || d.buf == nil || !a.cfg.IsTrusted(a.root) {
		return
	}
	if s, _ := m.Status(); s == langserver.Failed {
		return
	}
	if a.hover.cancel != nil {
		a.hover.cancel()
	}
	a.hover.seq++
	seq, gen, cmd, epoch, card := a.hover.seq, a.gen, a.hover.cmd, a.hover.epoch, a.hover.card
	snap := d.buf.Snapshot()
	pos := snap.Pos(r.Offset)
	line := snap.Line(pos.Line)
	ws, we := wordAt(line, pos.Col)
	if ws == we {
		return // not on a word
	}
	lineStart := snap.LineStart(pos.Line)
	key := hoverKey{path: d.path, version: snap.Version(), offset: lineStart + ws, cmd: cmd}
	if cached, ok := a.hover.cache[key]; ok && r.Offset >= cached.start && r.Offset < cached.end && time.Since(cached.at) < hoverCacheTTL {
		a.showHover(st, cmd, cached)
		return
	}
	var snapshots map[string]editor.Snapshot
	if cmd {
		snapshots = a.docSnapshots()
	}
	root, realRoot := a.root, a.realRoot
	ctx, cancel := context.WithTimeout(a.wsCtx, 10*time.Second)
	a.hover.cancel = cancel
	go func() {
		defer cancel()
		c, err := m.Get(ctx)
		if err != nil {
			return
		}
		if m.Sync(ctx, c, d.uri, snap) != nil {
			return
		}
		enc := c.Encoding()
		at := lsp.Position{Line: pos.Line, Character: lsp.ColumnToLSP(line, pos.Col, enc)}
		start, end := lineStart+ws, lineStart+we
		var md string
		var location *hoverLocation
		if cmd {
			locs, err := c.Definition(ctx, d.uri, at)
			targets, _ := targetsOf(locs)
			if err != nil || len(targets) == 0 {
				return
			}
			location = &hoverLocation{path: targets[0].path, line: targets[0].pos.Line + 1}
			md = definitionPreview(targets[0], root, realRoot, snapshots)
		} else {
			text, rng, err := c.Hover(ctx, d.uri, at)
			if err != nil || strings.TrimSpace(text) == "" {
				return
			}
			md = text
			if rng != nil && rng.Start.Line == pos.Line && rng.End.Line == pos.Line {
				start = lineStart + lsp.ColumnFromLSP(line, rng.Start.Character, enc)
				end = lineStart + lsp.ColumnFromLSP(line, rng.End.Character, enc)
			}
		}
		a.post.Post(func() {
			if a.gen != gen || a.hover.seq != seq || a.hover.epoch != epoch || a.docs[d.path] != d || d.buf == nil || d.buf.Version() != key.version {
				return // the pointer has moved on
			}
			if a.hover.card != card {
				return // a card at the caret was asked for since
			}
			visible := false
			for _, g := range a.groups() {
				if g.active == d.path && g.eds[d.path] == st {
					visible = true
					break
				}
			}
			if !visible {
				return
			}
			if a.hover.cache == nil || len(a.hover.cache) >= hoverCacheLimit {
				a.hover.cache = make(map[hoverKey]hoverResult)
			}
			result := hoverResult{start: start, end: end, markdown: md, location: location, at: time.Now()}
			a.hover.cache[key] = result
			a.showHover(st, cmd, result)
		})
	}()
}

// caretCard shows, over the caret of the focused editor, what ask
// answers from its language server, or none when it has nothing:
// IntelliJ's Quick Definition (Cmd+Y) and Parameter Info (Cmd+P). The card is the hover's, so the pointer's
// hovers and the keys close it as they close a hover.
func (a *App) caretCard(none string, ask func(ctx context.Context, c langserver.Client, uri string, at lsp.Position, enc string) (func(), error)) {
	g := a.focus
	if g == nil {
		return
	}
	d, st := a.docs[g.active], g.eds[g.active]
	if d == nil || d.buf == nil || st == nil {
		return
	}
	m := a.serverFor(d.path)
	if m == nil {
		a.note(locales.MsgNoLanguageServerIsConfiguredForThisFile(), false)
		return
	}
	if !a.cfg.IsTrusted(a.root) {
		a.trustAsk = true
		a.afterTrust = func() { a.caretCard(none, ask) }
		return
	}
	if a.hover.cardCancel != nil {
		a.hover.cardCancel()
	}
	a.hover.card++
	seq, gen, at := a.hover.card, a.gen, st.Cursor()
	snap := d.buf.Snapshot()
	pos := st.CursorPos()
	line := snap.Line(pos.Line)
	start, end := snap.Offset(pos), snap.Offset(pos)
	if ws, we := wordAt(line, pos.Col); ws != we {
		start, end = snap.LineStart(pos.Line)+ws, snap.LineStart(pos.Line)+we
	}
	ctx, cancel := context.WithTimeout(a.wsCtx, 10*time.Second)
	a.hover.cardCancel = cancel
	go func() {
		defer cancel()
		c, err := m.Get(ctx)
		if err == nil {
			err = m.Sync(ctx, c, d.uri, snap)
		}
		var build func()
		if err == nil {
			enc := c.Encoding()
			build, err = ask(ctx, c, d.uri, lsp.Position{Line: pos.Line, Character: lsp.ColumnToLSP(line, pos.Col, enc)}, enc)
		}
		a.post.Post(func() {
			if a.gen != gen || a.hover.card != seq || g.eds[g.active] != st || d.buf.Version() != snap.Version() || st.Cursor() != at {
				return // the caret has moved on
			}
			if err != nil {
				a.lspFailure(err)
				return
			}
			if build == nil {
				a.note(none, false)
				return
			}
			st.ShowHover(start, end, "", build)
			a.hover.cardEd, a.hover.cardAt, a.hover.cardStart, a.hover.cardEnd = st, at, start, end
		})
	}()
}

// quickDefinition is IntelliJ's Quick Definition: the code of the
// definition of the symbol at the caret, in a card, without going there.
func (a *App) quickDefinition() {
	snapshots := a.docSnapshots()
	root, realRoot := a.root, a.realRoot
	a.caretCard(locales.MsgNoDefinitionFound(), func(ctx context.Context, c langserver.Client, uri string, at lsp.Position, _ string) (func(), error) {
		locs, err := c.Definition(ctx, uri, at)
		targets, _ := targetsOf(locs)
		if err != nil || len(targets) == 0 {
			return nil, err
		}
		t := targets[0]
		md, location := definitionPreview(t, root, realRoot, snapshots), &hoverLocation{path: t.path, line: t.pos.Line + 1}
		return func() { a.hoverContent(md, location) }, nil
	})
}

// parameterInfo is IntelliJ's Parameter Info: the signature of the call
// around the caret, its parameter there in bold. Where no language
// server reads the file, Cmd+P keeps the key it had, Go to File.
func (a *App) parameterInfo() {
	if st := a.activeEditor(); st == nil || a.serverFor(a.activePath()) == nil {
		a.openQuickly()
		return
	}
	a.caretCard(locales.MsgNoParameterInfo(), func(ctx context.Context, c langserver.Client, uri string, at lsp.Position, _ string) (func(), error) {
		cl, ok := c.(langserver.SignatureHelpClient)
		if !ok {
			return nil, lsp.ErrUnsupported
		}
		s, err := cl.SignatureHelp(ctx, uri, at)
		if err != nil || s == nil {
			return nil, err
		}
		return func() { signatureContent(s) }, nil
	})
}

// signatureContent is a signature with its active parameter in bold.
func signatureContent(s *lsp.Signature) {
	var hits []int
	for i := s.Start; i < s.End && i < len(s.Label); {
		_, n := utf8.DecodeRuneInString(s.Label[i:])
		hits = append(hits, i)
		i += n
	}
	ui.Column().Style(style.MaxWidth(600)).Label(locales.MsgParameterInfo()).Children(func() {
		widget.HighlightTextStyle(s.Label, hits, 0, widget.FontSize(13), theme.Of().Text)
	})
}

// hideLink takes the Cmd link out of the text.
func (a *App) hideLink() {
	if a.hover.link != nil {
		a.hover.link.TextBackgrounds = nil
		a.hover.link = nil
	}
}

// renderHover keeps the editor's selectable hover and gives it the app's
// popover colors and a subtle elevation.
func (a *App) renderHover(ed *editor.State, panel ui.Element, h *editor.HoverCard) {
	if st := a.hover.cardEd; st != nil && st == ed {
		// The caret's card closes on Escape, which the window's shortcut
		// keeps from the editor, and once the caret moves on.
		if start, end := h.Range(); start == a.hover.cardStart && end == a.hover.cardEnd {
			closeCard := func() {
				if a.hover.cardEd == st {
					a.hover.cardEd = nil
					st.Run(editor.Cancel)
				}
			}
			panel.OverlayShortcut(0, ui.KeyEscape, closeCard)
			ui.Watch(func() int { st.CursorPos(); return st.Cursor() }, func(at, _ int) {
				if at != a.hover.cardAt {
					a.post.Post(closeCard)
				}
			})
		}
	}
	editor.DefaultHover(panel, h)
	panel.Style(style.Radius(8), style.MaxWidth(620), style.Padding(10, 12), style.Background(theme.Of().Popover),
		style.BorderWidth(1), style.BorderColor(theme.Of().PopoverEdge), style.Shadow(style.BoxShadow{Y: 3, Blur: 12, Color: theme.Shade(0.14)}))
}

// hoverContent lays a hover out as IntelliJ's Quick Documentation: the
// declaration's code, highlighted as in the editor, the text, then the
// sections as a table of gray labels and their values.
func (a *App) hoverContent(md string, location *hoverLocation) {
	doc := splitHover(md)
	pal := theme.Of()
	ui.Column().Style(style.MaxWidth(600), style.MaxHeight(420), style.Gap(8)).Children(func() {
		if location != nil {
			ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Tooltip(fmt.Sprintf("%s:%d", location.path, location.line)).Children(func() {
				glyph.File(filepath.Base(location.path), 13)
				ui.Row().Style(style.Align(style.Stretch), style.Gap(0), style.Shrink(1)).Children(func() {
					ui.Text(filepath.Base(location.path)).Style(style.FontSize(widget.FontSize(12)), style.TextColor(pal.Text), style.SingleLine(true), style.Shrink(1))
					ui.Textf(":%d", location.line).Style(style.FontSize(widget.FontSize(12)), style.TextColor(pal.Text), style.SingleLine(true), style.NoShrink(true))
				})
				parent := filepath.Base(filepath.Dir(location.path))
				if parent != "." && parent != string(filepath.Separator) {
					ui.Text(parent).Style(style.FontSize(widget.FontSize(11)), style.TextColor(pal.Muted), style.SingleLine(true), style.Shrink(1))
				}
			})
		}
		if doc.definition == "" && doc.body == "" && len(doc.sections) == 0 {
			return
		}
		ui.ScrollView().Style(style.MaxHeight(380), style.Shrink(1)).Label(locales.MsgHoverDocumentation()).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Gap(10)).Children(func() {
				if doc.definition != "" {
					markdown.View("```"+doc.lang+"\n"+doc.definition+"\n```", a.hoverMarkdown(true)).Style(style.Width(style.Fill))
				}
				if doc.body != "" {
					markdown.View(doc.body, a.hoverMarkdown(false)).Style(style.Width(style.Fill))
				}
				if len(doc.sections) > 0 {
					// IntelliJ's sections table: the labels in a column of
					// their own, gray, the values lined up beside them.
					ui.Row().Style(style.Align(style.Stretch), style.Gap(8)).Children(func() {
						ui.Column().Style(style.Gap(4), style.NoShrink(true)).Children(func() {
							for _, s := range doc.sections {
								ui.Text(s[0]+":").Style(style.FontSize(widget.FontSize(13)), style.TextColor(pal.Muted), style.SingleLine(true))
							}
						})
						ui.Column().Style(style.Gap(4), style.Shrink(1)).Children(func() {
							for _, s := range doc.sections {
								ui.Text(s[1]).Style(style.FontSize(widget.FontSize(13)), style.TextColor(pal.Text), style.SingleLine(true), style.Shrink(1))
							}
						})
					})
				}
			})
		})
	})
}

// hoverMarkdown is how hovers show Markdown: GitHub's, without math,
// since servers escape brackets as \[, which reads as display math; in
// the colors and font of the editor's code, and code blocks without a
// language or a copy button, as IntelliJ's documentation shows them. The
// definition's block has no box: the declaration reads as code.
func (a *App) hoverMarkdown(definition bool) *markdown.Options {
	o := &a.hover.body
	if definition {
		o = &a.hover.definition
	}
	if o.CodeBlock == nil {
		o.Extensions = parser.GFM
		o.ShareSelection = true
		o.CodeBlock = func(b *markdown.CodeBlockView) {
			box := ui.Column().Style(style.AlignSelf(style.Stretch), style.Overflow(style.Clip))
			if !definition {
				box.Style(style.Background(theme.Of().CodeBlock), style.Radius(4))
			}
			box.Children(func() { b.Body() })
		}
	}
	pal, font := theme.Of(), a.editorFont()
	size := widget.FontSize(13)
	cc := &markdown.CodeColors{Text: a.edTheme.Text}
	for k, t := range a.edTheme.Tokens {
		cc.Tokens[k] = markdown.TokenStyle{Color: t.Color, Italic: t.Italic, Bold: t.Bold}
	}
	th := markdown.Theme{
		FontSize: size, Text: pal.Text, Strong: pal.Text, Muted: pal.Muted, Rule: pal.Separator,
		Link: a.edTheme.TokenColor(editor.TokenLink), Code: a.edTheme.Text,
		CodeFont: font.Family, CodeSize: max(0.5, font.Size/size), CodeColors: cc,
	}
	if definition {
		// Zero is the default padding: a hair is none.
		th.CodeBlockPadding = 0.001
	}
	o.Theme = &th
	return o
}

// hoverDoc is a hover's Markdown cut as IntelliJ's Quick Documentation
// lays it out: the declaration's code, the text, and the sections at the
// end, gopls's "- Package path: …" items after its last rule.
type hoverDoc struct {
	lang, definition, body string
	sections               [][2]string
}

func splitHover(md string) hoverDoc {
	var d hoverDoc
	rest := strings.TrimLeft(strings.ReplaceAll(md, "\r\n", "\n"), " \t\n")
	if strings.HasPrefix(rest, "```") {
		info, after, _ := strings.Cut(rest[3:], "\n")
		if code, tail, ok := strings.Cut("\n"+after, "\n```"); ok {
			d.lang, d.definition = strings.TrimSpace(info), strings.Trim(code, "\n")
			_, rest, _ = strings.Cut(tail, "\n")
		}
	}
	lines := strings.Split(rest, "\n")
	for len(lines) > 0 && (strings.TrimSpace(lines[0]) == "" || isRule(lines[0])) {
		lines = lines[1:]
	}
	for i := len(lines) - 1; i >= 0; i-- {
		if isRule(lines[i]) {
			if s, ok := hoverSections(lines[i+1:]); ok {
				d.sections, lines = s, lines[:i]
			}
			break
		}
	}
	for len(lines) > 0 && (strings.TrimSpace(lines[len(lines)-1]) == "" || isRule(lines[len(lines)-1])) {
		lines = lines[:len(lines)-1]
	}
	d.body = strings.Join(lines, "\n")
	return d
}

// isRule reports whether a line of Markdown is a thematic break.
func isRule(line string) bool {
	t := strings.ReplaceAll(strings.TrimSpace(line), " ", "")
	return len(t) >= 3 && strings.Trim(t, t[:1]) == "" && strings.Contains("-*_", t[:1])
}

// hoverSections reads lines that are all "- Label: value" items.
func hoverSections(lines []string) ([][2]string, bool) {
	var out [][2]string
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == "" {
			continue
		}
		item, ok := strings.CutPrefix(t, "- ")
		if !ok {
			return nil, false
		}
		label, value, ok := strings.Cut(item, ": ")
		if !ok || label == "" || len(label) > 40 || strings.ContainsAny(label, "`[*_") {
			return nil, false
		}
		out = append(out, [2]string{label, strings.Trim(strings.TrimSpace(value), "`")})
	}
	return out, len(out) > 0
}

func (a *App) docSnapshots() map[string]editor.Snapshot {
	if len(a.docs) == 0 {
		return nil
	}
	out := make(map[string]editor.Snapshot, len(a.docs))
	for p, d := range a.docs {
		if d != nil && d.buf != nil {
			out[p] = d.buf.Snapshot()
		}
	}
	return out
}

// definitionPreview reads the declaration and its surrounding lines as Markdown.
func definitionPreview(t target, root, realRoot string, snapshots map[string]editor.Snapshot) string {
	var lines []string
	if snap, ok := snapshots[workspace.DocPath(root, realRoot, t.path)]; ok {
		lines = strings.Split(snap.String(), "\n")
	} else {
		data, err := os.ReadFile(t.path)
		if err != nil || len(data) > 4<<20 {
			return ""
		}
		lines = strings.Split(string(data), "\n")
	}
	if t.pos.Line < 0 || t.pos.Line >= len(lines) {
		return ""
	}
	from := max(0, t.pos.Line-docLinesAbove(lines, t.pos.Line))
	to := min(len(lines), t.pos.Line+12)
	snippet := strings.TrimRight(strings.ReplaceAll(strings.Join(lines[from:to], "\n"), "\r", ""), "\n")
	lang := strings.TrimPrefix(filepath.Ext(t.path), ".")
	return fmt.Sprintf("```%s\n%s\n```", lang, snippet)
}

// docLinesAbove counts the comment lines right above line, up to 6, so
// the preview shows a declaration's doc comment.
func docLinesAbove(lines []string, line int) int {
	n := 0
	for i := line - 1; i >= 0 && n < 6; i-- {
		if !strings.HasPrefix(strings.TrimSpace(lines[i]), "//") {
			break
		}
		n++
	}
	return n
}

// wordAt finds the identifier around byte col of line.
func wordAt(line string, col int) (start, end int) {
	isWord := func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) }
	col = min(max(col, 0), len(line))
	start, end = col, col
	for start > 0 {
		r, n := utf8.DecodeLastRuneInString(line[:start])
		if !isWord(r) {
			break
		}
		start -= n
	}
	for end < len(line) {
		r, n := utf8.DecodeRuneInString(line[end:])
		if !isWord(r) {
			break
		}
		end += n
	}
	return start, end
}
