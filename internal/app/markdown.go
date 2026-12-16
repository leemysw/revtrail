// INPUT: Markdown / SVG / HTML 文档与 internal/mdview。
// OUTPUT: 预览模式（仅编辑器 / 编辑器和预览 / 仅预览）切换、togglePreview（Cmd+I）、hasPreview 及 mdview 与 *App 的桥接。
// POS: Markdown、SVG 与 HTML 标签页预览的应用层适配（HTML 视图在 html_preview.go）。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/mdview"
)

func isMarkdown(path string) bool { return mdview.IsMarkdown(path) }

// hasPreview reports whether a file's editor offers IntelliJ's Editor
// Only, Editor and Preview and Preview Only: Markdown, SVG and HTML files.
func hasPreview(path string) bool {
	return isMarkdown(path) || strings.EqualFold(filepath.Ext(path), ".svg") || isHTML(path)
}

type markdownMode uint8

const (
	markdownSource markdownMode = iota
	markdownRendered
	markdownSideBySide
)

// togglePreview switches a file between its text and its preview alone,
// as Typora's source mode; from Editor and Preview it shows the preview.
// The keyboard follows to what is shown.
func (a *App) togglePreview(g *group) {
	if g == nil || !hasPreview(g.active) {
		return
	}
	mode := markdownRendered
	if g.markdownModes[g.active] == markdownRendered && !g.hexPreview[g.active] {
		mode = markdownSource
	}
	a.setMarkdownMode(g, mode)
	// A web view keeps the keys it has, Cmd+I too: an HTML page is shown
	// without the keyboard, so the same key comes back to the text.
	if !isHTML(g.active) || mode == markdownSource {
		a.focusGroupTarget = g
	}
}

func (a *App) setMarkdownMode(g *group, mode markdownMode) {
	a.focus = g
	delete(g.hexPreview, g.active)
	g.markdownModes[g.active] = mode
	a.saveConfigSoon()
}

func (d *doc) mdState() *mdview.State {
	if d.md == nil {
		d.md = mdview.NewState()
	}
	return d.md
}

func (a *App) markdownHost(g *group, d *doc) mdview.Host {
	return mdview.Host{
		Root:           func() string { return a.root },
		Context:        func() context.Context { return a.wsCtx },
		Post:           a.post.Post,
		Track:          a.track,
		OpenURL:        func(u string) { a.services.OpenURL(u) },
		WriteClipboard: func(s string) { a.services.WriteClipboard(s) },
		ShowInFolder:   mygo.Shell.ShowItemInFolder,
		SelectDir:      a.selectInProject,
		JumpAnchor:     func(fragment string) { a.jumpMarkdownAnchor(d, fragment) },
		Translate: func(quote, contextText string, saveNote func(note string)) {
			a.do(func() { a.translateText(quote, contextText, saveNote) })()
		},
		ReaderFontSize: func() float32 { return float32(a.cfg.MarkdownFontSize()) },
		ReaderWide:     func() bool { return a.cfg.ReaderWide },
		SetReaderPrefs: func(fontSize float32, wide bool) {
			a.do(func() {
				a.cfg.ReaderFontSize = float64(fontSize)
				a.cfg.ReaderWide = wide
				a.settingsChanged()
			})()
		},
		SideBySide: func() bool {
			return g != nil && g.markdownModes[d.path] == markdownSideBySide
		},
		OpenFile: func(p string, line, col int, frag string) {
			if from, hasFrom := a.here(); hasFrom {
				a.leave(from)
			}
			a.cancelNav()
			var pos *editor.Pos
			if line > 0 {
				p0 := editor.Pos{Line: line - 1, Col: max(0, col-1)}
				pos = &p0
			}
			targetDoc := a.openFile(p, pos)
			if line == 0 && frag != "" && targetDoc != nil && isMarkdown(p) {
				a.jumpMarkdownAnchor(targetDoc, frag)
			}
		},
	}
}

func (a *App) markdownView(g *group, d *doc) {
	switch {
	case isHTML(d.path):
		a.htmlPreview(g, d)
		return
	case !isMarkdown(d.path):
		a.svgPreview(g, d)
		return
	}
	d.mdState().View(d.path, d.untitled, d.buf, d.lossy, a.editorTheme, a.markdownHost(g, d), func(scroll ui.Element) {
		a.syncPreviewFocus(g, d.path, scroll, func() { scroll.Focus() })
	})
}

func (a *App) syncMarkdownScroll(d *doc, st *editor.State) {
	if d != nil && d.md != nil {
		d.md.SyncScroll(d.buf, st)
	}
}

func (a *App) jumpMarkdownAnchor(d *doc, fragment string) {
	if d == nil || fragment == "" {
		return
	}
	ms := d.mdState()
	ms.EnsureOptions(d.path, d.untitled, d.buf, d.lossy, a.markdownHost(a.focus, d))
	ms.SetAnchor(fragment)
	if d.buf == nil {
		ms.PendingAnchor = fragment
		return
	}
	if line, ok := ms.HeadingLineBySlug(d.buf, fragment); ok && a.focus != nil {
		if st := a.focus.eds[d.path]; st != nil {
			pos := clampPos(st.Buffer, editor.Pos{Line: line})
			st.GoTo(pos)
			st.ScrollTo(pos.Line)
		}
	}
}

func (a *App) markdownInput(d *doc, st *editor.State, ev editor.InputEvent) bool {
	if d == nil || !isMarkdown(d.path) {
		return false
	}
	return mdview.HandleInput(st, ev, a.services.ReadClipboard)
}

func markdownHeadings(d *doc) []mdview.Heading {
	if d == nil || d.buf == nil || !isMarkdown(d.path) {
		return nil
	}
	return d.mdState().Headings(d.buf)
}

func markdownWordStats(d *doc) mdview.Stats {
	if d == nil || d.buf == nil || !isMarkdown(d.path) {
		return mdview.Stats{}
	}
	return d.mdState().Stats(d.buf)
}
