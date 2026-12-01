// INPUT: lsp hover 与定义结果。
// OUTPUT: 悬浮文档、定义预览、Cmd 悬停链接，以及光标处的 Quick Definition（Cmd+Y）与 Parameter Info（Cmd+P）。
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

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"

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
	st.ShowHover(r.start, r.end, "", func(c *ui.Context) { hoverContent(c, r.markdown, r.location) })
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
func (a *App) caretCard(none string, ask func(ctx context.Context, c langserver.Client, uri string, at lsp.Position, enc string) (func(*ui.Context), error)) {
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
		var build func(*ui.Context)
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
			// A card nothing but a key asked for is placed by a frame of
			// its own; no pointer moves to draw one.
			a.services.Invalidate()
		})
	}()
}

// quickDefinition is IntelliJ's Quick Definition: the code of the
// definition of the symbol at the caret, in a card, without going there.
func (a *App) quickDefinition() {
	snapshots := a.docSnapshots()
	root, realRoot := a.root, a.realRoot
	a.caretCard(locales.MsgNoDefinitionFound(), func(ctx context.Context, c langserver.Client, uri string, at lsp.Position, _ string) (func(*ui.Context), error) {
		locs, err := c.Definition(ctx, uri, at)
		targets, _ := targetsOf(locs)
		if err != nil || len(targets) == 0 {
			return nil, err
		}
		t := targets[0]
		md, location := definitionPreview(t, root, realRoot, snapshots), &hoverLocation{path: t.path, line: t.pos.Line + 1}
		return func(c *ui.Context) { hoverContent(c, md, location) }, nil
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
	a.caretCard(locales.MsgNoParameterInfo(), func(ctx context.Context, c langserver.Client, uri string, at lsp.Position, _ string) (func(*ui.Context), error) {
		cl, ok := c.(interface {
			SignatureHelp(context.Context, string, lsp.Position) (*lsp.Signature, error)
		})
		if !ok {
			return nil, errUnsupported
		}
		s, err := cl.SignatureHelp(ctx, uri, at)
		if err != nil || s == nil {
			return nil, err
		}
		return func(c *ui.Context) { signatureContent(c, s) }, nil
	})
}

// signatureContent is a signature with its active parameter in bold.
func signatureContent(c *ui.Context, s *lsp.Signature) {
	var hits []int
	for i := s.Start; i < s.End && i < len(s.Label); {
		_, n := utf8.DecodeRuneInString(s.Label[i:])
		hits = append(hits, i)
		i += n
	}
	ui.Column(c).MaxWidth(600).Label(locales.MsgParameterInfo()).Children(func() {
		widget.HighlightTextStyle(c, s.Label, hits, 0, widget.FontSize(c, 13), theme.Of(c).Text)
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
func (a *App) renderHover(c *ui.Context, ed *editor.State, panel ui.Element, h *editor.HoverCard) {
	if st := a.hover.cardEd; st != nil && st == ed {
		// The caret's card is open while it draws: Cancel closes it after
		// this frame once the caret has moved, or on Escape, which the
		// window's shortcut keeps from the editor.
		if start, end := h.Range(); start == a.hover.cardStart && end == a.hover.cardEnd &&
			(panel.OverlayShortcut(0, ui.KeyEscape) || st.Cursor() != a.hover.cardAt) {
			a.hover.cardEd = nil
			a.post.Post(func() { st.Run(editor.Cancel) })
		}
	}
	editor.DefaultHover(c, panel, h)
	panel.Radius(8).MaxWidth(620).Background(theme.Of(c).Popover).Border(1, theme.Of(c).PopoverEdge).
		Shadow(0, 3, 12, 0, theme.Shade(0.14))
}

func hoverContent(c *ui.Context, md string, location *hoverLocation) {
	ui.Column(c).MaxWidth(600).MaxHeight(420).Gap(8).Children(func() {
		if location != nil {
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Tooltip(fmt.Sprintf("%s:%d", location.path, location.line)).Children(func() {
				glyph.File(c, filepath.Base(location.path), 13)
				ui.Row(c).Gap(0).Shrink(1).Children(func() {
					ui.Text(c, filepath.Base(location.path)).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Text).SingleLine().Shrink(1)
					ui.Text(c, fmt.Sprintf(":%d", location.line)).FontSize(widget.FontSize(c, 12)).TextColor(theme.Of(c).Text).SingleLine().Shrink(0)
				})
				parent := filepath.Base(filepath.Dir(location.path))
				if parent != "." && parent != string(filepath.Separator) {
					ui.Text(c, parent).FontSize(widget.FontSize(c, 11)).TextColor(theme.Of(c).Muted).SingleLine().Shrink(1)
				}
			})
		}
		if md != "" {
			ui.Scroll(c).MaxHeight(380).Shrink(1).Label(locales.MsgHoverDocumentation()).Children(func() {
				markdown.View(c, md, nil)
			})
		}
	})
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
