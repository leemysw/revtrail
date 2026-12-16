// INPUT: Markdown 预览里的 HTML 块、链接与图片，文件夹与网络上的图片。
// OUTPUT: 按 GitHub 显示的 HTML（对齐、标题、图片尺寸、链接图片、details 折叠、列表与表格）、带链接的图片行、行内代码链接、右键菜单与路径解析。
// POS: Markdown 预览对 GitHub 语法与工作区导航的补充。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package mdview

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/markdown/parser"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

const (
	htmlCacheLimit     = 256
	imageCacheLimit    = 64
	codeLinkCacheLimit = 256
	imageRetryCooldown = 30 * time.Second
)

var imageSlots = make(chan struct{}, 6)

type cachedImage struct {
	ready    *ui.Signal[bool] // src is loaded
	src      ui.ImageSource
	err      error
	loading  bool
	failedAt time.Time
}

type codeLinkCache struct {
	dest string
	ok   bool
}

func (s *State) renderBlock(docPath string, untitled bool, host Host, md *parser.Document, i int) bool {
	b := md.Block(i)
	s.mark(md, i)
	if b.Parent <= 0 {
		if opener, ok := detailsAround(md, i); ok {
			src := strings.ToLower(md.Lines(i))
			if b.Kind == parser.HTMLBlock && strings.Contains(src, "</details>") && strings.TrimSpace(strings.ReplaceAll(src, "</details>", "")) == "" {
				return true
			}
			// A block between an HTML block's <details> and its </details>
			// shows while the details are open.
			ui.Show(s.detailsOpen(s.foldKey(md.Block(opener).Start), false), func() {
				ui.Column().Style(style.Width(style.Fill)).Children(func() {
					markdown.View(md.Lines(i), s.plainOptions()).Style(style.Width(style.Fill))
				})
			})
			return true
		}
	}
	switch b.Kind {
	case parser.HTMLBlock:
		return s.renderHTML(docPath, untitled, host, md.Lines(i), fmt.Sprint(b.Start))
	case parser.Paragraph:
		imgs, ok := linkedImages(md.Inlines(i))
		if ok {
			s.imageRow(docPath, untitled, host, imgs, style.Start)
			return true
		}
		return s.renderAnnotatedBlock(docPath, untitled, host, md, i)
	case parser.Heading:
		return s.renderAnnotatedBlock(docPath, untitled, host, md, i)
	}
	return false
}

// detailsAround returns the top-level HTML block before block i that
// opens a <details> it does not close, when no block between them closes
// it: i is then inside the details.
func detailsAround(md *parser.Document, i int) (int, bool) {
	for j := i - 1; j >= 0; j-- {
		b := md.Block(j)
		if b.Parent > 0 || b.Kind != parser.HTMLBlock {
			continue
		}
		src := strings.ToLower(md.Lines(j))
		opens, closes := strings.Count(src, "<details"), strings.Count(src, "</details>")
		switch {
		case opens > closes:
			return j, true
		case closes > 0:
			return 0, false
		}
	}
	return 0, false
}

// foldKey is the key of the <details> an HTML block starting at start
// leaves open, as renderHTML made it.
func (s *State) foldKey(start int) string {
	if k, ok := s.folds[start]; ok {
		return k
	}
	return "fold/" + strconv.Itoa(start)
}

// plainOptions are the document's options without its own blocks, for a
// block shown inside folded details.
func (s *State) plainOptions() *markdown.Options {
	o := s.Options
	if s.plain == nil {
		s.plain = &markdown.Options{
			Extensions: o.Extensions, LoadImage: o.LoadImage, OnLink: o.OnLink, LinkMenu: o.LinkMenu,
			CodeLink: o.CodeLink, Math: o.Math, InlineMath: o.InlineMath, Code: o.Code,
		}
	}
	s.plain.Theme = o.Theme
	return s.plain
}

type htmlImage struct {
	src, alt, href string
	w, h           float32
}

func linkedImages(in []parser.Inline) ([]htmlImage, bool) {
	var imgs []htmlImage
	linked := false
	var walk func(from, to int, href string) bool
	walk = func(from, to int, href string) bool {
		for k := from; k < to; k = in[k].Next {
			n := in[k]
			switch n.Kind {
			case parser.Image:
				imgs = append(imgs, htmlImage{src: n.Dest, alt: parser.PlainText(in[k+1 : n.Next]), href: href})
			case parser.Link:
				linked = true
				if !walk(k+1, n.Next, n.Dest) {
					return false
				}
			case parser.SoftBreak, parser.LineBreak:
			case parser.Text:
				if strings.TrimSpace(n.Text) != "" {
					return false
				}
			default:
				return false
			}
		}
		return true
	}
	return imgs, walk(0, len(in), "") && linked && len(imgs) > 0
}

type htmlRender struct {
	state    *State
	docPath  string
	untitled bool
	host     Host
	key      string
	n        int
	lastKey  string // the last <details> it made
}

func (r *htmlRender) next() string {
	r.n++
	return r.key + "/" + strconv.Itoa(r.n)
}

func (s *State) renderHTML(docPath string, untitled bool, host Host, src, key string) bool {
	if s.html == nil {
		s.html = map[string][]*html.Node{}
	}
	nodes, ok := s.html[src]
	if !ok {
		if len(s.html) >= htmlCacheLimit {
			clear(s.html)
		}
		body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
		nodes, _ = html.ParseFragment(strings.NewReader(src), body)
		s.html[src] = nodes
	}
	if len(nodes) == 0 {
		return false
	}
	r := &htmlRender{state: s, docPath: docPath, untitled: untitled, host: host, key: key}
	ui.Column().Key(key).Style(style.Width(style.Fill), style.Gap(8)).Children(func() { r.blocks(nodes, style.Start) })
	lower := strings.ToLower(src)
	if strings.Count(lower, "<details") > strings.Count(lower, "</details>") && r.lastKey != "" {
		// The blocks up to its </details> fold with it (renderBlock).
		if s.folds == nil {
			s.folds = map[int]string{}
		}
		start, _ := strconv.Atoi(key)
		s.folds[start] = r.lastKey
	}
	return true
}

var htmlInline = map[string]bool{"a": true, "img": true, "b": true, "strong": true, "i": true, "em": true, "code": true, "span": true, "br": true,
	"sub": true, "sup": true, "kbd": true, "s": true, "del": true, "strike": true, "ins": true, "mark": true, "small": true, "picture": true, "source": true, "u": true}

func (r *htmlRender) blocks(nodes []*html.Node, align style.Alignment) {
	var run []*html.Node
	flush := func() {
		if len(run) > 0 {
			r.inline(run, align)
			run = nil
		}
	}
	for _, n := range nodes {
		switch {
		case n.Type == html.TextNode:
			run = append(run, n)
		case n.Type == html.ElementNode && htmlInline[n.Data]:
			run = append(run, n)
		case n.Type == html.ElementNode:
			flush()
			r.block(n, align)
		}
	}
	flush()
}

func children(n *html.Node) []*html.Node {
	var out []*html.Node
	for ch := n.FirstChild; ch != nil; ch = ch.NextSibling {
		out = append(out, ch)
	}
	return out
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func htmlAlign(n *html.Node, align style.Alignment) style.Alignment {
	if n.Data == "center" {
		return style.Center
	}
	switch strings.ToLower(attr(n, "align")) {
	case "center", "middle":
		return style.Center
	case "right":
		return style.End
	case "left":
		return style.Start
	}
	return align
}

func (r *htmlRender) block(n *html.Node, align style.Alignment) {
	align = htmlAlign(n, align)
	switch n.Data {
	case "script", "style", "head", "title", "meta", "link", "template":
	case "h1", "h2", "h3", "h4", "h5", "h6":
		r.markdown(strings.Repeat("#", int(n.Data[1]-'0'))+" "+inlineMarkdown(children(n)), align)
	case "hr":
		r.markdown("---", style.Start)
	case "pre":
		r.markdown("```\n"+strings.TrimRight(textOf(n), "\n")+"\n```", style.Start)
	case "ul", "ol", "table", "blockquote", "dl":
		r.markdown(blockMarkdown(n, ""), align)
	case "details":
		r.details(n, align)
	default:
		ui.Column().Key(r.next()).Style(style.Width(style.Fill), style.Align(align), style.Gap(8)).Children(func() { r.blocks(children(n), align) })
	}
}

func (r *htmlRender) details(n *html.Node, align style.Alignment) {
	key := r.next()
	open := r.state.detailsOpen(key, hasAttr(n, "open"))
	r.lastKey = key
	var summary []*html.Node
	var rest []*html.Node
	for _, ch := range children(n) {
		if ch.Type == html.ElementNode && ch.Data == "summary" && summary == nil {
			summary = children(ch)
			continue
		}
		rest = append(rest, ch)
	}
	ui.Column().Key(key).Style(style.Width(style.Fill), style.Gap(8)).Children(func() {
		head := ui.ButtonBase().Key("summary").Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center), style.Cursor(style.CursorPointer))
		head.Children(func() {
			glyph.Draw(glyph.Chevron, 10, theme.Of().Muted).Style(style.Rotate(func() float32 {
				if open.Get() {
					return 90
				}
				return 0
			}))
			text := strings.Join(strings.Fields(textOfNodes(summary)), " ")
			if text == "" {
				text = "Details"
			}
			ui.Text(text).Style(style.Grow(1))
		})
		head.OnClick(func() { open.Update(func(v bool) bool { return !v }) })
		ui.Show(open, func() {
			ui.Column().Key("body").Style(style.Width(style.Fill), style.Padding(0, 0, 0, 18), style.Gap(8)).Children(func() { r.blocks(rest, align) })
		})
	})
}

// detailsOpen returns whether the <details> of key shows its body,
// starting as open says.
func (s *State) detailsOpen(key string, open bool) *ui.Signal[bool] {
	if s.details == nil {
		s.details = map[string]*ui.Signal[bool]{}
	}
	if v := s.details[key]; v != nil {
		return v
	}
	v := ui.NewSignal(open)
	s.details[key] = v
	return v
}

func hasAttr(n *html.Node, key string) bool {
	for _, a := range n.Attr {
		if a.Key == key {
			return true
		}
	}
	return false
}

func (r *htmlRender) inline(run []*html.Node, align style.Alignment) {
	if imgs, ok := htmlImages(run, ""); ok && len(imgs) > 0 {
		r.state.imageRow(r.docPath, r.untitled, r.host, imgs, align)
		return
	}
	md := strings.TrimSpace(inlineMarkdown(run))
	if md == "" {
		return
	}
	r.markdown(md, align)
}

func (r *htmlRender) markdown(src string, align style.Alignment) {
	ui.Column().Key(r.next()).Style(style.Width(style.Fill), style.Align(align)).Children(func() {
		v := markdown.View(src, r.innerOptions())
		if align == style.Start {
			v.Style(style.Width(style.Fill))
		}
	})
}

func (r *htmlRender) innerOptions() *markdown.Options {
	s := r.state
	outer := s.Options
	if s.inner == nil {
		s.inner = &markdown.Options{LoadImage: outer.LoadImage, OnLink: outer.OnLink}
	}
	s.inner.Theme = outer.Theme
	return s.inner
}

func htmlImages(nodes []*html.Node, href string) ([]htmlImage, bool) {
	var imgs []htmlImage
	for _, n := range nodes {
		switch {
		case n.Type == html.TextNode:
			if strings.TrimSpace(n.Data) != "" {
				return nil, false
			}
		case n.Type != html.ElementNode:
		case n.Data == "br", n.Data == "source":
		case n.Data == "img":
			imgs = append(imgs, htmlImage{src: attr(n, "src"), alt: attr(n, "alt"), href: href, w: htmlSize(attr(n, "width")), h: htmlSize(attr(n, "height"))})
		case n.Data == "a" || n.Data == "picture" || n.Data == "span":
			h := href
			if n.Data == "a" {
				h = attr(n, "href")
			}
			inner, ok := htmlImages(children(n), h)
			if !ok {
				return nil, false
			}
			imgs = append(imgs, inner...)
		default:
			return nil, false
		}
	}
	return imgs, true
}

func htmlSize(s string) float32 {
	v, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(s), "px"), 32)
	if err != nil || v <= 0 {
		return 0
	}
	return float32(v)
}

var markdownEscaper = strings.NewReplacer("\\", "\\\\", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "<", "\\<", "`", "\\`", "#", "\\#")

func angle(dest string) string {
	return "<" + strings.NewReplacer("\\", "%5C", "<", "%3C", ">", "%3E", " ", "%20", "\n", "%0A").Replace(dest) + ">"
}

func inlineMarkdown(nodes []*html.Node) string {
	var sb strings.Builder
	for _, n := range nodes {
		switch n.Type {
		case html.TextNode:
			t := n.Data
			words := strings.Join(strings.Fields(t), " ")
			if t != "" && isSpace(t[0]) {
				words = " " + words
			}
			if t != "" && isSpace(t[len(t)-1]) && strings.TrimSpace(t) != "" {
				words += " "
			}
			sb.WriteString(markdownEscaper.Replace(words))
		case html.ElementNode:
			inner := inlineMarkdown(children(n))
			switch n.Data {
			case "a":
				sb.WriteString("[" + inner + "](" + angle(attr(n, "href")) + ")")
			case "img":
				sb.WriteString("![" + markdownEscaper.Replace(attr(n, "alt")) + "](" + angle(attr(n, "src")) + ")")
			case "b", "strong":
				sb.WriteString("**" + inner + "**")
			case "i", "em":
				sb.WriteString("*" + inner + "*")
			case "code", "kbd":
				sb.WriteString("`" + textOf(n) + "`")
			case "s", "del", "strike":
				sb.WriteString("~~" + inner + "~~")
			case "br":
				sb.WriteString("\\\n")
			case "sub", "sup", "mark", "ins", "u", "small":
				sb.WriteString("<" + n.Data + ">" + inner + "</" + n.Data + ">")
			case "script", "style":
			default:
				sb.WriteString(inner)
			}
		}
	}
	return sb.String()
}

func blockMarkdown(n *html.Node, indent string) string {
	var sb strings.Builder
	switch n.Data {
	case "ul", "ol":
		i := 1
		if v, err := strconv.Atoi(attr(n, "start")); err == nil {
			i = v
		}
		for _, li := range children(n) {
			if li.Type != html.ElementNode || li.Data != "li" {
				continue
			}
			marker := "- "
			if n.Data == "ol" {
				marker = strconv.Itoa(i) + ". "
				i++
			}
			var text []*html.Node
			var nested strings.Builder
			for _, ch := range children(li) {
				if ch.Type == html.ElementNode && (ch.Data == "ul" || ch.Data == "ol") {
					nested.WriteString(blockMarkdown(ch, indent+strings.Repeat(" ", len(marker))))
					continue
				}
				text = append(text, ch)
			}
			sb.WriteString(indent + marker + strings.TrimSpace(inlineMarkdown(text)) + "\n" + nested.String())
		}
	case "table":
		var rows [][]string
		var walk func(*html.Node)
		walk = func(x *html.Node) {
			for _, ch := range children(x) {
				if ch.Type != html.ElementNode {
					continue
				}
				if ch.Data == "tr" {
					var cells []string
					for _, cell := range children(ch) {
						if cell.Type == html.ElementNode && (cell.Data == "td" || cell.Data == "th") {
							cells = append(cells, strings.ReplaceAll(strings.TrimSpace(inlineMarkdown(children(cell))), "|", "\\|"))
						}
					}
					rows = append(rows, cells)
					continue
				}
				walk(ch)
			}
		}
		walk(n)
		if len(rows) == 0 {
			return ""
		}
		cols := 0
		for _, row := range rows {
			cols = max(cols, len(row))
		}
		line := func(cells []string) {
			for len(cells) < cols {
				cells = append(cells, "")
			}
			sb.WriteString(indent + "| " + strings.Join(cells, " | ") + " |\n")
		}
		sep := make([]string, cols)
		for i := range sep {
			sep[i] = "---"
		}
		line(rows[0])
		line(sep)
		for _, row := range rows[1:] {
			line(row)
		}
	case "blockquote":
		for _, l := range strings.Split(strings.TrimSpace(inlineMarkdown(children(n))), "\n") {
			sb.WriteString(indent + "> " + l + "\n")
		}
	case "dl":
		for _, ch := range children(n) {
			if ch.Type != html.ElementNode {
				continue
			}
			text := strings.TrimSpace(inlineMarkdown(children(ch)))
			if ch.Data == "dt" {
				text = "**" + text + "**"
			}
			sb.WriteString(indent + text + "\n\n")
		}
	}
	return sb.String()
}

func isSpace(b byte) bool { return b == ' ' || b == '\n' || b == '\t' || b == '\r' }

func textOf(n *html.Node) string {
	if n.Type == html.TextNode {
		return n.Data
	}
	return textOfNodes(children(n))
}

func textOfNodes(nodes []*html.Node) string {
	var sb strings.Builder
	for _, n := range nodes {
		sb.WriteString(textOf(n))
	}
	return sb.String()
}

func (s *State) imageRow(docPath string, untitled bool, host Host, imgs []htmlImage, align style.Alignment) {
	ui.Row().Style(style.Width(style.Fill), style.Wrap(true), style.Gap(4), style.Justify(align), style.Align(style.End)).Children(func() {
		for i, im := range imgs {
			el := s.imageView(host, im).Key(i)
			if im.href != "" {
				href := im.href
				el.Style(style.Cursor(style.CursorPointer)).Tooltip(href).OnClick(func() { s.OpenLink(docPath, untitled, href, host) })
			}
		}
	})
}

func (s *State) imageView(host Host, im htmlImage) ui.Element {
	if s.images == nil {
		s.images = map[string]*cachedImage{}
	}
	e := s.images[im.src]
	needLoad := e == nil
	if e != nil && !e.loading && e.src == nil && e.err != nil && time.Since(e.failedAt) >= imageRetryCooldown {
		needLoad = true
	}
	if needLoad {
		if e == nil {
			if len(s.images) >= imageCacheLimit {
				for k, v := range s.images {
					if !v.loading {
						delete(s.images, k)
						break
					}
				}
			}
			e = &cachedImage{ready: ui.NewSignal(false)}
			s.images[im.src] = e
		}
		e.loading = true
		e.failedAt = time.Time{}
		load := s.Options.LoadImage
		src := im.src
		ctx := context.Background()
		if host.Context != nil {
			if c0 := host.Context(); c0 != nil {
				ctx = c0
			}
		}
		post := host.Post
		go func() {
			select {
			case imageSlots <- struct{}{}:
				defer func() { <-imageSlots }()
			case <-ctx.Done():
				if post != nil {
					post(func() { e.loading = false; e.failedAt = time.Now() })
				}
				return
			}
			if ctx.Err() != nil {
				if post != nil {
					post(func() { e.loading = false; e.failedAt = time.Now() })
				}
				return
			}
			img, err := load(src)
			if post != nil {
				post(func() {
					e.src, e.err, e.loading = img, err, false
					if err != nil {
						e.failedAt = time.Now()
					}
					e.ready.Set(img != nil)
				})
			}
		}()
	}
	box := ui.ButtonBase().Style(style.Shrink(1), style.MinWidth(0)).Label(im.alt)
	box.Children(func() {
		ui.Show(e.ready, func() {
			w, h := ui.ImageSize(e.src)
			switch {
			case im.w > 0 && im.h > 0:
				w, h = im.w, im.h
			case im.w > 0 && w > 0:
				w, h = im.w, h*im.w/w
			case im.h > 0 && h > 0:
				w, h = w*im.h/h, im.h
			}
			ui.Image(func() ui.ImageSource { return e.src }).Fit(ui.Contain).Style(style.Width(w), style.Height(h), style.MaxWidth(850)).Label(im.alt)
		}, func() {
			alt := im.alt
			if alt == "" {
				alt = "image"
			}
			ui.Text("["+alt+"]").Style(style.FontSize(widget.FontSize(12)), style.TextColor(theme.Of().Muted))
		})
	})
	return box
}

// OpenLink follows an external URL, same-document #heading anchor, or local
// file/folder reference (with optional :line, :line:col, #Lline, or #heading).
func (s *State) OpenLink(docPath string, untitled bool, dest string, host Host) {
	u, err := url.Parse(dest)
	if err != nil {
		return
	}
	switch {
	case u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "mailto":
		if host.OpenURL != nil {
			host.OpenURL(dest)
		}
	case u.Scheme != "":
	case u.Path == "":
		if u.Fragment != "" && host.JumpAnchor != nil {
			host.JumpAnchor(u.Fragment)
		}
	default:
		root := ""
		if host.Root != nil {
			root = host.Root()
		}
		p, line, col, frag, ok := ResolveTarget(docPath, untitled, root, dest)
		if !ok {
			return
		}
		info, err := os.Stat(p)
		if err != nil {
			return
		}
		if info.IsDir() {
			if host.SelectDir != nil {
				host.SelectDir(p)
			}
			return
		}
		if host.OpenFile != nil {
			host.OpenFile(p, line, col, frag)
		}
	}
}

// LinkMenu builds the context menu for a Markdown link.
func (s *State) LinkMenu(m *ui.Menu, docPath string, untitled bool, dest string, host Host) {
	u, err := url.Parse(dest)
	if err != nil {
		m.EditItems()
		return
	}
	if u.Scheme == "http" || u.Scheme == "https" || u.Scheme == "mailto" {
		m.Item(locales.MdOpenLink()).OnClick(func() {
			s.OpenLink(docPath, untitled, dest, host)
		})
		m.Item(locales.MdCopyLink()).OnClick(func() {
			if host.WriteClipboard != nil {
				host.WriteClipboard(dest)
			}
		})
		m.Separator()
		m.EditItems()
		return
	}
	root := ""
	if host.Root != nil {
		root = host.Root()
	}
	p, _, _, _, ok := ResolveTarget(docPath, untitled, root, dest)
	if ok {
		m.Item(locales.MsgOpen()).OnClick(func() {
			s.OpenLink(docPath, untitled, dest, host)
		})
		m.Item(locales.CommandCopyPath()).OnClick(func() {
			if host.WriteClipboard != nil {
				host.WriteClipboard(p)
			}
		})
		m.Item(locales.TabRevealInFinder()).OnClick(func() {
			if host.ShowInFolder != nil {
				host.ShowInFolder(p)
			}
		})
		m.Separator()
	}
	m.EditItems()
}

// CodeLink checks whether inline code names an existing workspace or relative
// file (optionally with :line, :line:col, #Lline, or #heading), cached per
// buffer version.
func (s *State) CodeLink(docPath string, untitled bool, buf *editor.Buffer, root, code string) (string, bool) {
	if s == nil || buf == nil {
		return "", false
	}
	trimmed := strings.TrimSpace(code)
	if len(trimmed) < 2 || len(trimmed) > 260 || strings.ContainsAny(trimmed, " \t\r\n") || trimmed[0] == '-' || trimmed[0] == '$' || trimmed[0] == '#' {
		return "", false
	}
	ver := buf.Version()
	if s.codeLinks == nil || s.codeVer != ver {
		s.codeLinks = map[string]codeLinkCache{}
		s.codeVer = ver
	}
	if cached, ok := s.codeLinks[trimmed]; ok {
		return cached.dest, cached.ok
	}
	res := codeLinkCache{}
	if strings.ContainsAny(trimmed, "/\\.") && !strings.Contains(trimmed, "://") {
		if _, _, _, _, ok := ResolveTarget(docPath, untitled, root, trimmed); ok {
			res = codeLinkCache{dest: trimmed, ok: true}
		}
	}
	if len(s.codeLinks) >= codeLinkCacheLimit {
		clear(s.codeLinks)
	}
	s.codeLinks[trimmed] = res
	return res.dest, res.ok
}

// ResolveTarget parses a local link or inline code reference with optional
// :line, :line:col, #Lline, or #heading and resolves it to an existing path.
func ResolveTarget(docPath string, untitled bool, root, raw string) (resolved string, line, col int, fragment string, ok bool) {
	pathPart := raw
	if before, after, hasFrag := strings.Cut(pathPart, "#"); hasFrag {
		pathPart, fragment = before, after
		if l, parsed := ParseLineFragment(fragment); parsed {
			line = l
			fragment = ""
		}
	}
	if unescaped, err := url.PathUnescape(pathPart); err == nil {
		pathPart = unescaped
	}
	if line == 0 {
		pathPart, line, col = SplitPathLineCol(pathPart)
	}
	if pathPart == "" {
		return "", 0, 0, "", false
	}
	for _, cand := range pathCandidates(docPath, untitled, root, pathPart) {
		if _, err := os.Stat(cand); err == nil {
			return cand, line, col, fragment, true
		}
	}
	return "", 0, 0, "", false
}

func pathCandidates(docPath string, untitled bool, root, pathPart string) []string {
	var out []string
	clean := filepath.FromSlash(pathPart)
	if strings.HasPrefix(pathPart, "/") && root != "" {
		out = append(out, filepath.Join(root, clean))
		out = append(out, clean)
		return out
	}
	if filepath.IsAbs(clean) {
		return []string{clean}
	}
	if docPath != "" && !untitled {
		out = append(out, filepath.Join(filepath.Dir(docPath), clean))
	}
	if root != "" {
		p := filepath.Join(root, clean)
		if len(out) == 0 || out[0] != p {
			out = append(out, p)
		}
	}
	return out
}

// ParseLineFragment parses GitHub-style #L42 or #L42-L50 line fragments.
func ParseLineFragment(frag string) (int, bool) {
	if len(frag) < 2 || (frag[0] != 'L' && frag[0] != 'l') {
		return 0, false
	}
	rest := frag[1:]
	if before, _, hasRange := strings.Cut(rest, "-"); hasRange {
		rest = before
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

// SplitPathLineCol splits trailing :line or :line:col suffixes from a path.
func SplitPathLineCol(s string) (path string, line, col int) {
	i := strings.LastIndexByte(s, ':')
	if i <= 0 || i == len(s)-1 {
		return s, 0, 0
	}
	n1, err := strconv.Atoi(s[i+1:])
	if err != nil || n1 <= 0 {
		return s, 0, 0
	}
	rest := s[:i]
	if j := strings.LastIndexByte(rest, ':'); j > 0 && j < len(rest)-1 {
		if n2, err := strconv.Atoi(rest[j+1:]); err == nil && n2 > 0 {
			return rest[:j], n2, n1
		}
	}
	return rest, n1, 0
}
