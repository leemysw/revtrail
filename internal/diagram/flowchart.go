// INPUT: Mermaid flowchart / graph 的语句行。
// OUTPUT: parseFlowchart 解析出的 graph：节点形状与文字、链式与 & 连接的边（线型、箭头、文字）、嵌套 subgraph；cleanText 处理 <br>、实体与 Markdown 字符串。
// POS: Mermaid 流程图的解析；样式语句（classDef、style、click 等）不影响排版，跳过。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package diagram

import (
	"fmt"
	"html"
	"regexp"
	"strings"
	"unicode"
)

// shapeOpeners pair the brackets around a node's text with its shape,
// longest first.
var shapeOpeners = []struct{ open, close, shape string }{
	{"(((", ")))", shapeDouble},
	{"((", "))", shapeCircle},
	{"([", "])", shapeStadium},
	{"[[", "]]", shapeSub},
	{"[(", ")]", shapeCylinder},
	{"[/", "/]", shapeLean},
	{"[/", `\]`, shapeTrap},
	{`[\`, `\]`, shapeLeanAlt},
	{`[\`, "/]", shapeTrapAlt},
	{"{{", "}}", shapeHexagon},
	{"{", "}", shapeDiamond},
	{"(", ")", shapeRound},
	{"[", "]", shapeRect},
	{">", "]", shapeAsym},
}

var (
	// textLink is a link with its text inside: A-- text -->B.
	textLink  = regexp.MustCompile(`^\s*([xo<]?)(--|==|-\.)\s*([^\s\->.=|][^|]*?)\s*(-{2,}|={2,}|\.+-+)([>xo]?)`)
	plainLink = regexp.MustCompile(`^\s*([xo<]?)(-{2,}|={2,}|-\.+-|~~~)([>xo]?)`)
	pipeText  = regexp.MustCompile(`^\s*\|([^|]*)\|`)
	tags      = regexp.MustCompile(`(?i)<br\s*/?>`)
	anyTag    = regexp.MustCompile(`<[^>]+>`)
	entity    = regexp.MustCompile(`#([a-zA-Z]+|\d+);`)
	fontIcon  = regexp.MustCompile(`fa[bklrs]?:fa-[\w-]+\s*`)
)

// cleanText is a label as Mermaid shows it: quotes and Markdown string
// marks taken off, <br> made a line break, other tags dropped, entities
// decoded.
func cleanText(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		s = s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '`' && s[len(s)-1] == '`' {
		s = strings.ReplaceAll(s[1:len(s)-1], "**", "")
	}
	s = tags.ReplaceAllString(s, "\n")
	s = anyTag.ReplaceAllString(s, "")
	s = fontIcon.ReplaceAllString(s, "")
	s = entity.ReplaceAllStringFunc(s, func(e string) string { return html.UnescapeString("&" + e[1:]) })
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, `\n`, "\n")
	var out []string
	for _, l := range strings.Split(s, "\n") {
		out = append(out, strings.TrimSpace(l))
	}
	return strings.Join(out, "\n")
}

// isIDRune reports whether r can be in a node's id.
func isIDRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '$' || r > unicode.MaxASCII && !unicode.IsSpace(r) && !unicode.IsPunct(r)
}

// scanID reads a node id at the start of s: words joined by single
// dashes, so A-1 is an id and A-->B a link.
func scanID(s string) (string, string) {
	rs := []rune(s)
	i := 0
	for i < len(rs) {
		if isIDRune(rs[i]) {
			i++
			continue
		}
		if rs[i] == '-' && i > 0 && i+1 < len(rs) && isIDRune(rs[i+1]) && isIDRune(rs[i-1]) {
			i++
			continue
		}
		break
	}
	return string(rs[:i]), string(rs[i:])
}

// scanNode reads a node, its shape and text optional, at the start of s.
func scanNode(s string) (id, text, shape, rest string, ok bool) {
	s = strings.TrimLeft(s, " \t")
	id, rest = scanID(s)
	if id == "" {
		return "", "", "", s, false
	}
	for _, o := range shapeOpeners {
		if !strings.HasPrefix(rest, o.open) {
			continue
		}
		body := rest[len(o.open):]
		if t := strings.TrimLeft(body, " "); strings.HasPrefix(t, `"`) {
			if end := strings.Index(t[1:], `"`); end >= 0 {
				after := strings.TrimLeft(t[end+2:], " ")
				if strings.HasPrefix(after, o.close) {
					return id, t[:end+2], o.shape, after[len(o.close):], true
				}
			}
		}
		if end := strings.Index(body, o.close); end >= 0 {
			// A closer the opener's text contains, as ( in [a (b)], is
			// the next opener's.
			if o.shape == shapeLean || o.shape == shapeLeanAlt {
				if other := strings.Index(body, map[string]string{shapeLean: `\]`, shapeLeanAlt: "/]"}[o.shape]); other >= 0 && other < end {
					continue
				}
			}
			return id, body[:end], o.shape, body[end+len(o.close):], true
		}
	}
	if strings.HasPrefix(rest, "@{") {
		if end := strings.Index(rest, "}"); end >= 0 {
			text, shape = metaShape(rest[2:end])
			return id, text, shape, rest[end+1:], true
		}
	}
	return id, "", "", rest, true
}

// metaShape reads Mermaid's node metadata, as @{ shape: diam, label: "x" }.
func metaShape(meta string) (text, shape string) {
	for _, kv := range strings.Split(meta, ",") {
		k, v, _ := strings.Cut(kv, ":")
		v = strings.TrimSpace(v)
		switch strings.TrimSpace(k) {
		case "label":
			text = v
		case "shape":
			shape = map[string]string{
				"rect": shapeRect, "rounded": shapeRound, "stadium": shapeStadium, "subproc": shapeSub,
				"cyl": shapeCylinder, "circle": shapeCircle, "dbl-circ": shapeDouble, "diam": shapeDiamond,
				"hex": shapeHexagon, "lean-r": shapeLean, "lean-l": shapeLeanAlt, "trap-b": shapeTrap, "trap-t": shapeTrapAlt,
			}[v]
		}
	}
	return text, shape
}

// stripClass drops a node's :::class.
func stripClass(rest string) string {
	if strings.HasPrefix(rest, ":::") {
		_, after := scanID(rest[3:])
		return after
	}
	return rest
}

type link struct {
	text       string
	line       lineStyle
	head, tail headKind
}

func headOf(c string) headKind {
	switch c {
	case ">", "<":
		return headArrow
	case "o":
		return headCircle
	case "x":
		return headCross
	}
	return headNone
}

func lineOf(body string) lineStyle {
	switch {
	case body == "~~~":
		return lineHidden
	case strings.Contains(body, "="):
		return lineThick
	case strings.Contains(body, "."):
		return lineDotted
	}
	return lineSolid
}

// scanLink reads a link at the start of s.
func scanLink(s string) (link, string, bool) {
	if m := textLink.FindStringSubmatch(s); m != nil {
		l := link{text: m[3], line: lineOf(m[2] + m[4]), tail: headOf(m[1]), head: headOf(m[5])}
		return l, s[len(m[0]):], true
	}
	if m := plainLink.FindStringSubmatch(s); m != nil {
		l := link{line: lineOf(m[2]), tail: headOf(m[1]), head: headOf(m[3])}
		rest := s[len(m[0]):]
		if p := pipeText.FindStringSubmatch(rest); p != nil {
			l.text, rest = p[1], rest[len(p[0]):]
		}
		return l, rest, true
	}
	return link{}, s, false
}

var entityEnd = regexp.MustCompile(`[&#][a-zA-Z0-9]+$`)

// splitStatements splits a line at semicolons outside quotes, but for
// those that end entities, as &nbsp;.
func splitStatements(l string) []string {
	var out []string
	quoted, start := false, 0
	for i, r := range l {
		switch {
		case r == '"':
			quoted = !quoted
		case r == ';' && !quoted && !entityEnd.MatchString(l[start:i]):
			out = append(out, l[start:i])
			start = i + 1
		}
	}
	return append(out, l[start:])
}

var skipped = []string{"classDef ", "class ", "style ", "linkStyle ", "click ", "accTitle", "accDescr", "title "}

// parseFlowchart parses a flowchart's statements.
func parseFlowchart(dir string, body []string) (*graph, error) {
	g := newGraph(dir)
	var stack []*group
	for _, raw := range body {
		for _, st := range splitStatements(raw) {
			st = strings.TrimSpace(st)
			if st == "" || hasAnyPrefix(st, skipped) {
				continue
			}
			var in *group
			if len(stack) > 0 {
				in = stack[len(stack)-1]
			}
			switch {
			case st == "end":
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
				continue
			case strings.HasPrefix(st, "direction "):
				if in == nil {
					g.dir = normDir(strings.TrimPrefix(st, "direction "))
				}
				continue
			case strings.HasPrefix(st, "subgraph"):
				id, label := subgraphTitle(strings.TrimSpace(strings.TrimPrefix(st, "subgraph")))
				stack = append(stack, g.group(id, label, in))
				continue
			}
			if err := g.flowStatement(st, in); err != nil {
				return nil, err
			}
		}
	}
	return g, nil
}

func hasAnyPrefix(s string, ps []string) bool {
	for _, p := range ps {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// subgraphTitle reads "id[title]", "id [title]", "\"title\"" or a title
// of words, which is its id too.
func subgraphTitle(s string) (id, label string) {
	if s == "" {
		return fmt.Sprintf("\x01%p", &s), ""
	}
	if i := strings.Index(s, "["); i > 0 && strings.HasSuffix(s, "]") {
		return strings.TrimSpace(s[:i]), cleanText(s[i+1 : len(s)-1])
	}
	return cleanText(s), cleanText(s)
}

// flowStatement parses nodes joined by links: A & B --> C -->|x| D.
func (g *graph) flowStatement(st string, in *group) error {
	var prev []string
	var pending link
	rest := st
	for {
		var ids []string
		for {
			id, text, shape, r, ok := scanNode(rest)
			if !ok {
				return fmt.Errorf("cannot read %q", strings.TrimSpace(rest))
			}
			n := g.node(id, in)
			if n.group == nil && in != nil {
				// Named in a subgraph, a node made outside goes in it.
				n.group = in
				in.nodes = append(in.nodes, n)
			}
			if shape != "" {
				n.shape = shape
			}
			if text != "" {
				n.label = cleanText(text)
			}
			ids = append(ids, id)
			rest = strings.TrimLeft(stripClass(r), " \t")
			if !strings.HasPrefix(rest, "&") {
				break
			}
			rest = rest[1:]
		}
		for _, a := range prev {
			for _, b := range ids {
				pending.apply(g.connect(a, b, in))
			}
		}
		if strings.TrimSpace(rest) == "" {
			return nil
		}
		l, r, ok := scanLink(rest)
		if !ok {
			return fmt.Errorf("cannot read %q", strings.TrimSpace(rest))
		}
		pending, rest, prev = l, r, ids
	}
}

func (l link) apply(e *edge) {
	e.label = cleanText(l.text)
	e.line, e.head, e.tail = l.line, l.head, l.tail
}
