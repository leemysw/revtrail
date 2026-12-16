// INPUT: HTML 文件的文档、所在窗口（mygo.Window.NewWebView）、internal/annotations 批注持久化、internal/annotui 共享批注界面与 internal/theme 荧光笔色板。
// OUTPUT: isHTML；htmlPreview：HTML 文件在网页视图里的预览、顶部荧光笔工具栏、右键批注/翻译菜单、DOM 高亮同步、右侧批注侧栏与编辑弹窗；closeHTMLPreview 释放网页视图。
// POS: 编辑器预览模式中 HTML 的一种，与 Markdown、PDF、SVG 的预览并列，共享同一套无侵入荧光笔批注与选词翻译体系。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/annotations"
	"revtrail/internal/annotui"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

func isHTML(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm", ".xhtml":
		return true
	}
	return false
}

type htmlSelection struct {
	Quote  string `json:"quote"`
	Prefix string `json:"prefix"`
	Suffix string `json:"suffix"`
	Offset int    `json:"offset"`
}

// htmlView is an HTML file's preview, as IntelliJ's: the file in a web
// view, which loads it from disk, so that its pictures, styles and scripts
// next to it load too, and again each time it is saved. The page stays
// Untrusted (cannot call Go); Go drives highlight rendering and selection
// capture from outside via Page.Eval and Page.OnContextMenu.
type htmlView struct {
	web     *mygo.WebView
	err     error
	loaded  bool
	version uint64 // of the buffer the page shows
	offLoad func()
	offMenu func()

	annotsLoaded bool
	annotsPath   string
	annots       []annotations.Entry
	annotsRev    *ui.Signal[uint64]
	annotSidebar *ui.Signal[bool]
	annotFilter  *ui.Signal[annotations.Color]
	annotFocused *ui.Signal[string]
	annotEditor  *ui.Signal[*annotui.EditorState]
	pendingSel   htmlSelection
	lastSyncKey  string
}

func newHTMLView() *htmlView {
	return &htmlView{
		annotsRev:    ui.NewSignal[uint64](0),
		annotSidebar: ui.NewSignal(false),
		annotFilter:  ui.NewSignal(annotations.Color("")),
		annotFocused: ui.NewSignal(""),
		annotEditor:  ui.NewSignal[*annotui.EditorState](nil),
	}
}

func (hv *htmlView) ensureAnnotationsLoaded(d *doc) {
	if d == nil || d.untitled || d.path == "" {
		return
	}
	if hv.annotsLoaded && hv.annotsPath == d.path {
		return
	}
	hv.annotsLoaded = true
	hv.annotsPath = d.path
	entries, err := annotations.Load(d.path)
	if err != nil {
		entries = nil
	}
	hv.annots = entries
	hv.annotsRev.Set(hv.annotsRev.Peek() + 1)
}

func (hv *htmlView) saveAnnotations(d *doc, entries []annotations.Entry) {
	annotations.SortEntries(entries)
	hv.annots = entries
	hv.annotsRev.Set(hv.annotsRev.Peek() + 1)
	if d != nil && !d.untitled && d.path != "" {
		_ = annotations.Save(d.path, entries)
	}
}

func (hv *htmlView) addAnnotation(d *doc, sel htmlSelection, color annotations.Color, note string) annotations.Entry {
	now := time.Now().UTC()
	entry := annotations.Entry{
		ID:        annotations.NewID(),
		Kind:      annotations.KindHTML,
		Color:     annotations.NormalizeColor(color),
		Quote:     strings.TrimSpace(sel.Quote),
		Prefix:    sel.Prefix,
		Suffix:    sel.Suffix,
		BlockHint: sel.Offset,
		Note:      strings.TrimSpace(note),
		CreatedAt: now,
		UpdatedAt: now,
	}
	cur := append([]annotations.Entry(nil), hv.annots...)
	cur = append(cur, entry)
	hv.saveAnnotations(d, cur)
	hv.annotFocused.Set(entry.ID)
	if entry.Note != "" {
		hv.annotSidebar.Set(true)
	}
	return entry
}

func (hv *htmlView) updateAnnotation(d *doc, id string, color annotations.Color, note string) {
	cur := append([]annotations.Entry(nil), hv.annots...)
	for i := range cur {
		if cur[i].ID == id {
			cur[i].Color = annotations.NormalizeColor(color)
			cur[i].Note = strings.TrimSpace(note)
			cur[i].UpdatedAt = time.Now().UTC()
			break
		}
	}
	hv.saveAnnotations(d, cur)
}

func (hv *htmlView) deleteAnnotation(d *doc, id string) {
	cur := slices.DeleteFunc(append([]annotations.Entry(nil), hv.annots...), func(e annotations.Entry) bool {
		return e.ID == id
	})
	if hv.annotFocused.Peek() == id {
		hv.annotFocused.Set("")
	}
	hv.saveAnnotations(d, cur)
}

func (a *App) htmlPreview(g *group, d *doc) {
	hv := d.html
	if hv == nil {
		hv = newHTMLView()
		d.html = hv
		if h, ok := a.host.(*windowHost); ok {
			hv.web, hv.err = h.win.NewWebView(mygo.WebViewOptions{Page: mygo.PageOptions{Untrusted: true}})
			if hv.web != nil {
				a.wireHTMLPage(d, hv)
			}
		}
	}
	hv.ensureAnnotationsLoaded(d)
	if hv.web == nil {
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			t := ui.Text(locales.HtmlPreviewUnavailable()).Style(s.TextColor(theme.Of().Muted))
			if hv.err != nil {
				t.Tooltip(hv.err.Error())
			}
		})
		return
	}
	// Edits show once saved, as the page reads the file.
	a.sync(func() {
		a.loadHTMLPreview(d, hv)
		a.syncHTMLHighlightsIfNeeded(hv)
	})
	a.htmlPreviewLayout(g, d, hv, func() {
		view := ui.WebView(hv.web).Style(s.Grow(1), s.Basis(0), s.MinWidth(0), s.Height(s.Fill)).Label(locales.HtmlPreview())
		a.syncPreviewFocus(g, d.path, view, hv.web.Focus)
	})
}

func (a *App) htmlPreviewLayout(g *group, d *doc, hv *htmlView, content func()) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0)).Children(func() {
		a.htmlToolbar(d, hv)
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Stretch)).Children(func() {
			content()
			ui.Show(hv.annotSidebar.Get, func() {
				ui.Dynamic(func() {
					_ = hv.annotsRev.Get()
					entries := hv.annots
					focused := hv.annotFocused.Get()
					annotui.Sidebar(
						entries,
						hv.annotFilter,
						focused,
						func(e annotations.Entry) {
							hv.annotFocused.Set(e.ID)
							a.syncHTMLHighlights(hv, false)
							a.scrollHTMLHighlight(hv, e.ID)
						},
						func(e annotations.Entry) {
							hv.annotFocused.Set(e.ID)
							hv.annotEditor.Set(annotui.NewEditorState(e.ID, e.Quote, e.Color, e.Note))
						},
						func(e annotations.Entry) {
							hv.deleteAnnotation(d, e.ID)
							a.syncHTMLHighlights(hv, false)
						},
						func() { hv.annotSidebar.Set(false) },
					)
				})
			})
		})
	})
	ui.DynamicOn(hv.annotEditor.Get, func(ed *annotui.EditorState) {
		if ed == nil {
			return
		}
		annotui.NoteModal(
			ed,
			func(color annotations.Color, note string) {
				if ed.EntryID == "" {
					hv.addAnnotation(d, hv.pendingSel, color, note)
					a.syncHTMLHighlights(hv, true)
				} else {
					hv.updateAnnotation(d, ed.EntryID, color, note)
					a.syncHTMLHighlights(hv, false)
				}
				hv.annotEditor.Set(nil)
			},
			func() {
				if ed.EntryID != "" {
					hv.deleteAnnotation(d, ed.EntryID)
					a.syncHTMLHighlights(hv, false)
				}
				hv.annotEditor.Set(nil)
			},
			func() { hv.annotEditor.Set(nil) },
		)
	})
	_ = g
}

func (a *App) htmlToolbar(d *doc, hv *htmlView) {
	pal := theme.Of()
	ui.Row().Style(
		s.Width(s.Fill), s.Height(30), s.Padding(0, 12), s.Gap(6), s.Align(s.Center),
		s.Background(pal.Editor), s.BorderColor(pal.Separator), s.BorderWidth(0, 0, 1, 0),
	).Children(func() {
		// Five highlighter swatches + Add Note + Translate operating on the
		// active WebView text selection. KeepFocus preserves the DOM selection
		// until Page.Eval captures it.
		for _, color := range annotations.Colors {
			c := color
			tip := locales.AnnotHighlight() + " · " + annotui.ColorLabel(c)
			btn := ui.ButtonBase().Label(tip).Tooltip(tip).KeepFocus().Style(
				s.Width(20), s.Height(20), s.Radius(10), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(pal.Pill)), s.Pressed(s.Background(pal.Pill)),
			)
			btn.Children(func() {
				ui.Box().Style(s.Width(11), s.Height(11), s.Radius(5.5), s.Background(annotui.Dot(c)))
			})
			btn.OnClick(func() {
				a.captureHTMLSelection(d, hv, "", func(sel htmlSelection) {
					hv.addAnnotation(d, sel, c, "")
					a.syncHTMLHighlights(hv, true)
				})
			})
		}

		ui.Box().Style(s.Width(1), s.Height(14), s.Margin(0, 2), s.Background(pal.Separator))

		noteBtn := ui.ButtonBase().Label(locales.AnnotAddNote()).Tooltip(locales.AnnotAddNote()).KeepFocus().Style(
			s.Height(22), s.Padding(0, 7), s.Gap(4), s.Radius(4), s.Align(s.Center),
			s.Hover(s.Background(pal.Pill)), s.Pressed(s.Background(pal.Pill)),
		)
		noteBtn.Children(func() {
			glyph.Draw(glyph.GitOpen, 12, pal.Muted)
			ui.Text(locales.AnnotAddNote()).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Text), s.SingleLine(true))
		})
		noteBtn.OnClick(func() {
			a.captureHTMLSelection(d, hv, "", func(sel htmlSelection) {
				hv.pendingSel = sel
				hv.annotEditor.Set(annotui.NewEditorState("", sel.Quote, annotations.Yellow, ""))
			})
		})

		trBtn := ui.ButtonBase().Label(locales.TranslateAction()).Tooltip(locales.TranslateAction()).KeepFocus().Style(
			s.Height(22), s.Padding(0, 7), s.Gap(4), s.Radius(4), s.Align(s.Center),
			s.Hover(s.Background(pal.Pill)), s.Pressed(s.Background(pal.Pill)),
		)
		trBtn.Children(func() {
			glyph.Draw(glyph.AISparkle, 12, pal.Muted)
			ui.Text(locales.TranslateAction()).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Text), s.SingleLine(true))
		})
		trBtn.OnClick(func() {
			a.captureHTMLSelection(d, hv, "", func(sel htmlSelection) {
				a.translateHTMLSelection(d, hv, sel)
			})
		})

		ui.Box().Style(s.Grow(1))

		sideBtn := ui.ButtonBase().Label(locales.AnnotTitle()).Tooltip(locales.AnnotTitle()).KeepFocus().Style(
			s.Height(22), s.Padding(0, 8), s.Gap(5), s.Radius(4), s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				if hv.annotSidebar.Get() {
					return s.Background(pal.SelectedRow)
				}
				return s.Hover(s.Background(pal.Pill))
			}),
		)
		sideBtn.Children(func() {
			glyph.Draw(glyph.GitOpen, 12, pal.Muted)
			ui.Text(locales.AnnotTitle()).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Text), s.SingleLine(true))
			ui.Dynamic(func() {
				_ = hv.annotsRev.Get()
				if n := len(hv.annots); n > 0 {
					ui.Box().Style(s.Padding(0, 5), s.Radius(8), s.Background(pal.Pill)).Children(func() {
						ui.Text(strconv.Itoa(n)).Style(s.FontSize(widget.FontSize(10)), s.TextColor(pal.Muted), s.SingleLine(true))
					})
				}
			})
		})
		sideBtn.OnClick(func() { hv.annotSidebar.Set(!hv.annotSidebar.Peek()) })
	})
}

func (a *App) wireHTMLPage(d *doc, hv *htmlView) {
	page := hv.web.Page()
	if page == nil {
		return
	}
	hv.offLoad = page.OnDidFinishLoad(func() {
		a.post.Post(func() {
			if d.html != hv {
				return
			}
			hv.lastSyncKey = ""
			a.syncHTMLHighlights(hv, false)
		})
	})
	hv.offMenu = page.OnContextMenu(func(e *mygo.ContextMenuEvent) {
		if e == nil || e.Menu == nil {
			return
		}
		selText := strings.TrimSpace(e.SelectionText)
		if selText != "" {
			var colorItems []*mygo.MenuItem
			for _, color := range annotations.Colors {
				c := color
				colorItems = append(colorItems, &mygo.MenuItem{
					Label: annotui.ColorLabel(c),
					Click: func(*mygo.MenuItem, *mygo.Window) {
						a.captureHTMLSelection(d, hv, selText, func(sel htmlSelection) {
							hv.addAnnotation(d, sel, c, "")
							a.syncHTMLHighlights(hv, true)
						})
					},
				})
			}
			e.Menu.Append(
				mygo.Separator(),
				&mygo.MenuItem{Label: locales.AnnotHighlight(), Submenu: colorItems},
				&mygo.MenuItem{
					Label: locales.AnnotAddNote(),
					Click: func(*mygo.MenuItem, *mygo.Window) {
						a.captureHTMLSelection(d, hv, selText, func(sel htmlSelection) {
							hv.pendingSel = sel
							hv.annotEditor.Set(annotui.NewEditorState("", sel.Quote, annotations.Yellow, ""))
						})
					},
				},
				&mygo.MenuItem{
					Label: locales.TranslateAction(),
					Click: func(*mygo.MenuItem, *mygo.Window) {
						a.captureHTMLSelection(d, hv, selText, func(sel htmlSelection) {
							a.translateHTMLSelection(d, hv, sel)
						})
					},
				},
			)
		}
		if len(hv.annots) > 0 {
			e.Menu.Append(
				mygo.Separator(),
				&mygo.MenuItem{
					Label: locales.AnnotTitle(),
					Click: func(*mygo.MenuItem, *mygo.Window) {
						a.post.Post(func() {
							if d.html == hv {
								hv.annotSidebar.Set(!hv.annotSidebar.Peek())
							}
						})
					},
				},
			)
		}
	})
}

func (a *App) translateHTMLSelection(d *doc, hv *htmlView, sel htmlSelection) {
	ctxText := strings.TrimSpace(sel.Prefix + sel.Quote + sel.Suffix)
	a.translateText(sel.Quote, ctxText, func(note string) {
		hv.addAnnotation(d, sel, annotations.Blue, note)
		a.syncHTMLHighlights(hv, true)
	})
}

func (a *App) captureHTMLSelection(d *doc, hv *htmlView, fallback string, onReady func(htmlSelection)) {
	if hv == nil || hv.web == nil || hv.web.IsDestroyed() {
		return
	}
	page := hv.web.Page()
	if page == nil {
		return
	}
	gen := a.gen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		raw, _ := page.EvalContext(ctx, htmlCaptureSelectionJS)
		var sel htmlSelection
		if str, ok := raw.(string); ok && str != "" {
			_ = json.Unmarshal([]byte(str), &sel)
		}
		sel.Quote = strings.TrimSpace(sel.Quote)
		if sel.Quote == "" {
			sel.Quote = strings.TrimSpace(fallback)
		}
		a.post.Post(func() {
			if a.gen != gen || d.html != hv {
				return
			}
			if sel.Quote == "" {
				a.note(locales.TranslateNoSelection(), false)
				return
			}
			onReady(sel)
		})
	}()
}

func (a *App) syncHTMLHighlightsIfNeeded(hv *htmlView) {
	if hv == nil || hv.web == nil || !hv.loaded || hv.web.IsDestroyed() {
		return
	}
	dark := a.theme == nil || a.theme.Dark
	key := fmt.Sprintf("%d|%s|%t|%s", hv.annotsRev.Peek(), hv.annotFocused.Peek(), dark, a.colorThemeKey())
	if key == hv.lastSyncKey {
		return
	}
	a.syncHTMLHighlights(hv, false)
}

func (a *App) syncHTMLHighlights(hv *htmlView, clearSel bool) {
	if hv == nil || hv.web == nil || !hv.loaded || hv.web.IsDestroyed() {
		return
	}
	page := hv.web.Page()
	if page == nil {
		return
	}
	dark := a.theme == nil || a.theme.Dark
	hv.lastSyncKey = fmt.Sprintf("%d|%s|%t|%s", hv.annotsRev.Peek(), hv.annotFocused.Peek(), dark, a.colorThemeKey())
	script := htmlRenderHighlightsScript(hv.annots, hv.annotFocused.Peek(), theme.For(dark), clearSel)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_, _ = page.EvalContext(ctx, script)
	}()
}

func (a *App) scrollHTMLHighlight(hv *htmlView, id string) {
	if hv == nil || hv.web == nil || !hv.loaded || hv.web.IsDestroyed() || id == "" {
		return
	}
	page := hv.web.Page()
	if page == nil {
		return
	}
	idJSON, _ := json.Marshal(id)
	script := fmt.Sprintf(`(function(id){var el=document.querySelector('mark[data-revtrail-annot='+JSON.stringify(id)+']');if(el){el.scrollIntoView({behavior:'smooth',block:'center'});}})(%s);`, string(idJSON))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, _ = page.EvalContext(ctx, script)
	}()
}

// loadHTMLPreview shows the page of d in hv: again once d is saved.
func (a *App) loadHTMLPreview(d *doc, hv *htmlView) {
	if v := d.buf.Version(); !hv.loaded || v != hv.version && !d.buf.Modified() {
		page := hv.web.Page()
		hv.lastSyncKey = ""
		switch {
		case d.untitled:
			page.LoadHTML(d.buf.String(), "")
		case hv.loaded:
			page.Reload() // where the page was scrolled to stays
		default:
			if err := page.LoadFile(d.path); err != nil {
				page.LoadHTML(d.buf.String(), "")
			}
		}
		hv.loaded, hv.version = true, v
	}
}

// closeHTMLPreview lets the web view of a document's preview go.
func (d *doc) closeHTMLPreview() {
	if d.html != nil {
		if d.html.offLoad != nil {
			d.html.offLoad()
		}
		if d.html.offMenu != nil {
			d.html.offMenu()
		}
		if d.html.web != nil {
			d.html.web.Destroy()
		}
	}
	d.html = nil
}

func cssColor(c s.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("rgba(%d,%d,%d,%.3f)", c.R, c.G, c.B, float64(c.A)/255.0)
}

type htmlRenderEntry struct {
	ID     string `json:"id"`
	Color  string `json:"color"`
	Quote  string `json:"quote"`
	Prefix string `json:"prefix"`
	Suffix string `json:"suffix"`
	Offset int    `json:"offset"`
	Note   string `json:"note"`
}

func htmlHighlightCSS(pal *theme.Palette) string {
	type pair struct {
		name      annotations.Color
		fill, dot s.Color
	}
	pairs := []pair{
		{annotations.Yellow, pal.HighlightYellow, pal.HighlightYellowDot},
		{annotations.Green, pal.HighlightGreen, pal.HighlightGreenDot},
		{annotations.Blue, pal.HighlightBlue, pal.HighlightBlueDot},
		{annotations.Pink, pal.HighlightPink, pal.HighlightPinkDot},
		{annotations.Purple, pal.HighlightPurple, pal.HighlightPurpleDot},
	}
	var b strings.Builder
	b.WriteString("mark[data-revtrail-annot]{color:inherit!important;border-radius:2px;padding:0 1px;box-decoration-break:clone;-webkit-box-decoration-break:clone;}")
	for _, p := range pairs {
		fmt.Fprintf(&b,
			"mark[data-revtrail-annot][data-color=%q]{background:%s!important;border-bottom:1.8px solid %s!important;}"+
				"mark[data-revtrail-annot][data-color=%q][data-noted=\"1\"]{border-bottom-width:2.1px!important;}"+
				"mark[data-revtrail-annot][data-color=%q][data-focused=\"1\"]{border-bottom-width:2.5px!important;}",
			string(p.name), cssColor(p.fill), cssColor(p.dot),
			string(p.name),
			string(p.name),
		)
	}
	return b.String()
}

func htmlRenderHighlightsScript(entries []annotations.Entry, focusedID string, pal *theme.Palette, clearSel bool) string {
	items := make([]htmlRenderEntry, 0, len(entries))
	for _, e := range entries {
		if strings.TrimSpace(e.Quote) == "" {
			continue
		}
		items = append(items, htmlRenderEntry{
			ID:     e.ID,
			Color:  string(annotations.NormalizeColor(e.Color)),
			Quote:  e.Quote,
			Prefix: e.Prefix,
			Suffix: e.Suffix,
			Offset: e.BlockHint,
			Note:   e.Note,
		})
	}
	payload, _ := json.Marshal(struct {
		CSS      string            `json:"css"`
		Entries  []htmlRenderEntry `json:"entries"`
		Focused  string            `json:"focused"`
		ClearSel bool              `json:"clearSel"`
	}{
		CSS:      htmlHighlightCSS(pal),
		Entries:  items,
		Focused:  focusedID,
		ClearSel: clearSel,
	})
	return fmt.Sprintf(htmlRenderHighlightsJS, string(payload))
}

const htmlCaptureSelectionJS = `(function(){
  try {
    var sel = window.getSelection();
    if (!sel || sel.rangeCount === 0 || sel.isCollapsed) return "";
    var quote = sel.toString();
    if (!quote || !quote.trim()) return "";
    var range = sel.getRangeAt(0);
    var skip = {SCRIPT:1,STYLE:1,NOSCRIPT:1,TEXTAREA:1,INPUT:1,SELECT:1,OPTION:1,SVG:1};
    var walker = document.createTreeWalker(document.body || document.documentElement, NodeFilter.SHOW_TEXT, {
      acceptNode: function(n) {
        var p = n.parentElement;
        while (p) { if (skip[p.tagName]) return NodeFilter.FILTER_REJECT; p = p.parentElement; }
        return n.nodeValue ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_SKIP;
      }
    });
    var full = "", startOff = -1, endOff = -1, node;
    while ((node = walker.nextNode())) {
      var len = node.nodeValue.length;
      if (node === range.startContainer) startOff = full.length + range.startOffset;
      if (node === range.endContainer) endOff = full.length + range.endOffset;
      full += node.nodeValue;
    }
    if (startOff < 0) {
      var idx = full.indexOf(quote);
      if (idx >= 0) { startOff = idx; endOff = idx + quote.length; }
    }
    var prefix = "", suffix = "", offset = 0;
    if (startOff >= 0) {
      offset = startOff;
      prefix = full.slice(Math.max(0, startOff - 32), startOff);
      var endPos = endOff >= startOff ? endOff : startOff + quote.length;
      suffix = full.slice(endPos, Math.min(full.length, endPos + 32));
    }
    return JSON.stringify({quote: quote, prefix: prefix, suffix: suffix, offset: offset});
  } catch (e) { return ""; }
})()`

const htmlRenderHighlightsJS = `(function(cfg){
  try {
    var root = document.body || document.documentElement;
    if (!root) return;
    var st = document.getElementById("revtrail-annot-style");
    if (!st) {
      st = document.createElement("style");
      st.id = "revtrail-annot-style";
      (document.head || document.documentElement).appendChild(st);
    }
    st.textContent = cfg.css || "";

    var marks = root.querySelectorAll("mark[data-revtrail-annot]");
    for (var i = 0; i < marks.length; i++) {
      var m = marks[i], p = m.parentNode;
      if (!p) continue;
      while (m.firstChild) p.insertBefore(m.firstChild, m);
      p.removeChild(m);
      p.normalize();
    }

    if (cfg.clearSel) {
      var sel = window.getSelection();
      if (sel) sel.removeAllRanges();
    }

    if (!cfg.entries || cfg.entries.length === 0) return;

    var skip = {SCRIPT:1,STYLE:1,NOSCRIPT:1,TEXTAREA:1,INPUT:1,SELECT:1,OPTION:1,SVG:1};
    var walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT, {
      acceptNode: function(n) {
        var p = n.parentElement;
        while (p) { if (skip[p.tagName]) return NodeFilter.FILTER_REJECT; p = p.parentElement; }
        return n.nodeValue ? NodeFilter.FILTER_ACCEPT : NodeFilter.FILTER_SKIP;
      }
    });
    var nodes = [], full = "", node;
    while ((node = walker.nextNode())) {
      var start = full.length;
      var val = node.nodeValue;
      nodes.push({node: node, start: start, end: start + val.length});
      full += val;
    }
    if (!full) return;

    var normChars = [], normMap = [];
    var prevWS = false;
    for (var i = 0; i < full.length; i++) {
      var ch = full[i];
      if (/\s/.test(ch)) {
        if (!prevWS) { normChars.push(" "); normMap.push(i); prevWS = true; }
      } else {
        normChars.push(ch); normMap.push(i); prevWS = false;
      }
    }
    var normFull = normChars.join("");

    function scoreMatch(pos, endPos, e) {
      var sc = 1;
      if (e.prefix) {
        var pre = full.slice(Math.max(0, pos - e.prefix.length), pos);
        if (pre === e.prefix) sc += 120;
        else if (e.prefix.length >= 6 && pre.slice(-6) === e.prefix.slice(-6)) sc += 50;
      }
      if (e.suffix) {
        var suf = full.slice(endPos, Math.min(full.length, endPos + e.suffix.length));
        if (suf === e.suffix) sc += 120;
        else if (e.suffix.length >= 6 && suf.slice(0, 6) === e.suffix.slice(0, 6)) sc += 50;
      }
      if (e.offset >= 0) {
        var dist = Math.abs(pos - e.offset);
        sc += Math.max(0, 40 - Math.floor(dist / 20));
      }
      return sc;
    }

    function locate(e) {
      var q = e.quote;
      var best = null, bestSc = -1, from = 0;
      while (true) {
        var idx = full.indexOf(q, from);
        if (idx < 0) break;
        var sc = scoreMatch(idx, idx + q.length, e);
        if (sc > bestSc) { bestSc = sc; best = {start: idx, end: idx + q.length}; }
        from = idx + 1;
      }
      if (best) return best;
      var nq = q.replace(/\s+/g, " ").trim();
      if (!nq) return null;
      from = 0;
      while (true) {
        var nidx = normFull.indexOf(nq, from);
        if (nidx < 0) break;
        var s0 = normMap[nidx];
        var eIdx = nidx + nq.length - 1;
        var e0 = (eIdx + 1 < normMap.length) ? normMap[eIdx + 1] : full.length;
        var sc = scoreMatch(s0, e0, e);
        if (sc > bestSc) { bestSc = sc; best = {start: s0, end: e0}; }
        from = nidx + 1;
      }
      return best;
    }

    var hits = [];
    for (var i = 0; i < cfg.entries.length; i++) {
      var e = cfg.entries[i];
      var r = locate(e);
      if (r && r.end > r.start) {
        hits.push({start: r.start, end: r.end, entry: e});
      }
    }
    hits.sort(function(a, b) { return a.start - b.start || a.end - b.end; });

    var slices = [];
    var cursor = 0;
    for (var i = 0; i < hits.length; i++) {
      var h = hits[i];
      var s0 = Math.max(h.start, cursor);
      if (s0 >= h.end) continue;
      cursor = h.end;
      for (var j = 0; j < nodes.length; j++) {
        var tn = nodes[j];
        if (tn.end <= s0) continue;
        if (tn.start >= h.end) break;
        var a0 = Math.max(s0, tn.start) - tn.start;
        var b0 = Math.min(h.end, tn.end) - tn.start;
        if (b0 > a0) {
          slices.push({node: tn.node, from: a0, to: b0, entry: h.entry});
        }
      }
    }

    for (var i = slices.length - 1; i >= 0; i--) {
      var sl = slices[i];
      var cur = sl.node;
      if (!cur.parentNode) continue;
      if (sl.to < cur.nodeValue.length) cur.splitText(sl.to);
      var target = sl.from > 0 ? cur.splitText(sl.from) : cur;
      var mark = document.createElement("mark");
      mark.setAttribute("data-revtrail-annot", sl.entry.id);
      mark.setAttribute("data-color", sl.entry.color);
      if (sl.entry.note) {
        mark.setAttribute("data-noted", "1");
        mark.setAttribute("title", sl.entry.note);
      }
      if (cfg.focused && cfg.focused === sl.entry.id) {
        mark.setAttribute("data-focused", "1");
      }
      target.parentNode.insertBefore(mark, target);
      mark.appendChild(target);
    }
  } catch (e) {}
})(%s);`
