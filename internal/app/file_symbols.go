// INPUT: 当前文件的 lsp DocumentSymbols。
// OUTPUT: File Structure（@ 查询）的符号拉取、过滤与结构导航栏。
// POS: 当前文件符号视图。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/langserver"
	"revtrail/internal/languages"
	"revtrail/internal/lsp"
	"revtrail/internal/mdview"
	"revtrail/internal/search"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

func (a *App) filterFileSymbols() {
	q := &a.quick
	query := strings.ToLower(strings.TrimSpace(q.query[1:]))
	q.symbols = nil
	for _, symbol := range q.fileSymbols {
		if strings.Contains(strings.ToLower(symbol.name), query) {
			q.symbols = append(q.symbols, symbol)
		}
	}
	q.results = make([]search.Scored, len(q.symbols))
}

func (a *App) searchFileSymbols() {
	q := &a.quick
	d := a.docs[q.filePath]
	if d != nil && d.buf != nil && isMarkdown(d.path) {
		headings := markdownHeadings(d)
		symbols := make([]quickSymbol, 0, len(headings))
		for _, h := range headings {
			prefix := strings.Repeat("  ", max(0, h.Level-1))
			symbols = append(symbols, quickSymbol{
				name:   prefix + h.Title,
				enc:    "utf-8",
				anchor: h.Slug,
				target: target{path: d.path, pos: lsp.Position{Line: h.Line}},
			})
		}
		q.symbolCancel, q.symbolLoading, q.symbolErr = nil, false, nil
		q.fileLoaded, q.fileSymbols = true, symbols
		a.filterFileSymbols()
		return
	}
	m := a.serverFor(q.filePath)
	if d == nil || d.buf == nil || m == nil {
		q.symbolErr = errors.New(a.noServerMessage(q.filePath))
		return
	}
	gen, request, query := a.gen, q.gen, q.query
	q.symbolLoading = true
	q.symbolCancel = a.requestFileSymbols(d, m, func(symbols []quickSymbol, err error) {
		if a.gen != gen || q.gen != request || !q.open || q.query != query || a.activePath() != d.path {
			return
		}
		q.symbolCancel, q.symbolLoading, q.symbolErr = nil, false, err
		q.fileLoaded, q.fileSymbols = err == nil, symbols
		a.filterFileSymbols()
	})
}

func (a *App) requestFileSymbols(d *doc, m *langserver.Server, done func([]quickSymbol, error)) context.CancelFunc {
	snap, docURI, path := d.buf.Snapshot(), d.uri, d.path
	ctx, cancel := context.WithTimeout(a.wsCtx, 20*time.Second)
	unsupported := locales.Catalog.Format(i18n.Locale(), "fileSymbolsUnsupported", nil)
	go func() {
		defer cancel()
		client, err := m.Get(ctx)
		var symbols []quickSymbol
		if err == nil {
			err = m.Sync(ctx, client, docURI, snap)
		}
		if err == nil {
			if provider, ok := client.(langserver.DocumentSymbolClient); ok {
				var result []lsp.DocumentSymbol
				result, err = provider.DocumentSymbols(ctx, docURI)
				for _, symbol := range result {
					symbols = append(symbols, quickSymbol{name: symbol.Name, enc: client.Encoding(), target: target{path: path, pos: symbol.Position}})
				}
			} else {
				err = errors.New(unsupported)
			}
		}
		a.post.Post(func() {
			if a.docs[path] == d && d.buf.Version() == snap.Version() && a.serverFor(path) == m {
				done(symbols, err)
			}
		})
	}()
	return cancel
}

type structureView struct {
	doc     *doc
	version uint64
	server  *langserver.Server
	cancel  context.CancelFunc
	symbols []quickSymbol
	err     error
}

// structureNavigator is the Structure tool window: the active file's
// symbols, or a Markdown file's headings.
func (a *App) structureNavigator() {
	ui.Row().Style(style.Height(editorTabBarHeight), style.Width(style.Fill), style.Align(style.Center), style.Padding(0, 10), style.BorderColor(theme.Of().Hairline), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Text(locales.ToolStructure()).Style(style.FontWeight(style.Bold), style.FontSize(widget.FontSize(12)))
	})
	a.sync(a.syncStructure)
	hint := func(text string) {
		ui.Text(text).Style(style.FontSize(widget.FontSize(12)), style.TextColor(theme.Of().Muted), style.Padding(10))
	}
	on(a, a.structureState, func(state string) {
		switch state {
		case "markdown":
			a.markdownStructureNavigator()
		case "none":
			hint(locales.FileSymbolsOpenText())
		case "trust":
			ui.Button(locales.MsgTrustFolderToSearchSymbols()).OnClick(a.do(func() { a.trustAsk = true }))
		case "server":
			hint(locales.MsgNoLanguageServerIsConfiguredForThisFile())
		case "javascript":
			hint(locales.MsgJavaScriptIntelligenceIsOff())
		case "loading":
			hint(locales.MsgSearchingSymbols())
		case "error":
			ui.Text(a.text(func() string {
				if a.structure != nil && a.structure.err != nil {
					return a.structure.err.Error()
				}
				return ""
			})).Style(style.FontSize(widget.FontSize(12)), style.TextColor(theme.Of().Muted), style.Padding(10))
		case "empty":
			hint(locales.ToolNoStructure())
		default:
			symbols := func() []quickSymbol {
				a.track()
				if a.structure == nil {
					return nil
				}
				return a.structure.symbols
			}
			key := func(s quickSymbol) string {
				return fmt.Sprintf("%s\x00%d:%d", s.name, s.target.pos.Line, s.target.pos.Character)
			}
			ui.List(symbols, key, func(s quickSymbol, _ ui.ListRow) {
				b := ui.ButtonBase().Style(style.Width(style.Fill), style.Height(24), style.Padding(0, 10), style.Align(style.Center), style.Hover(style.Background(theme.Of().Pill))).Label(s.name)
				b.Children(func() {
					ui.Text(s.name).Style(style.FontSize(widget.FontSize(12)), style.SingleLine(true), style.Shrink(1))
				})
				b.OnClick(a.do(func() {
					if from, ok := a.here(); ok {
						a.cancelNav()
						a.jump(a.focus, from, s.target, s.enc)
					}
				}))
			}).Style(style.Grow(1), style.Width(style.Fill))
		}
	})
}

// structureState names what the Structure tool window shows.
func (a *App) structureState() string {
	d := a.docs[a.activePath()]
	switch {
	case d != nil && d.buf != nil && isMarkdown(d.path):
		if len(markdownHeadings(d)) == 0 {
			return "empty"
		}
		return "markdown"
	case d == nil || a.activeEditor() == nil:
		return "none"
	case !a.cfg.IsTrusted(a.root):
		return "trust"
	case a.serverFor(d.path) == nil && languages.JavaScript(d.path) && !a.cfg.JavaScript:
		return "javascript"
	case a.serverFor(d.path) == nil:
		return "server"
	}
	v := a.structure
	switch {
	case v == nil || v.cancel != nil:
		return "loading"
	case v.err != nil:
		return "error"
	case len(v.symbols) == 0:
		return "empty"
	}
	return "symbols"
}

// syncStructure asks the language server for the active file's symbols
// as the file, its text or its server changes.
func (a *App) syncStructure() {
	d := a.docs[a.activePath()]
	stop := func() {
		if a.structure != nil && a.structure.cancel != nil {
			a.structure.cancel()
		}
		a.structure = nil
	}
	if d != nil && d.buf != nil && isMarkdown(d.path) || d == nil || a.activeEditor() == nil || !a.cfg.IsTrusted(a.root) {
		stop()
		return
	}
	m := a.serverFor(d.path)
	if m == nil {
		stop()
		return
	}
	v := a.structure
	if v == nil || v.doc != d || v.version != d.buf.Version() || v.server != m {
		stop()
		v = &structureView{doc: d, version: d.buf.Version(), server: m}
		a.structure = v
		v.cancel = a.requestFileSymbols(d, m, func(symbols []quickSymbol, err error) { v.cancel, v.symbols, v.err = nil, symbols, err })
	}
}

func (a *App) markdownStructureNavigator() {
	headings := func() []mdview.Heading {
		a.track()
		return markdownHeadings(a.docs[a.activePath()])
	}
	key := func(h mdview.Heading) string { return fmt.Sprintf("%d\x00%d\x00%s", h.Line, h.Level, h.Title) }
	ui.List(headings, key, func(h mdview.Heading, _ ui.ListRow) {
		indent := float32(10 + max(0, h.Level-1)*10)
		b := ui.ButtonBase().Style(style.Width(style.Fill), style.Height(24), style.Padding(0, 10, 0, indent), style.Align(style.Center), style.Hover(style.Background(theme.Of().Pill))).Label(h.Title)
		b.Children(func() {
			ui.Text(h.Title).Style(style.FontSize(widget.FontSize(12)), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1))
		})
		b.OnClick(a.do(func() {
			d := a.docs[a.activePath()]
			if d == nil {
				return
			}
			if from, ok := a.here(); ok {
				a.cancelNav()
				a.jump(a.focus, from, target{path: d.path, pos: lsp.Position{Line: h.Line}}, "utf-8")
			}
			a.jumpMarkdownAnchor(d, h.Slug)
		}))
	}).Style(style.Grow(1), style.Width(style.Fill))
}
