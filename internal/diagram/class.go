// INPUT: Mermaid classDiagram 的语句行。
// OUTPUT: parseClass 解析出的 graph：类（标题、«注解»、属性栏、方法栏，泛型 ~T~ 写成 <T>）、关系（继承、实现、组合、聚合、关联、依赖，两端的基数与文字）、namespace 分组与注释。
// POS: Mermaid 类图的解析；样式与交互语句不影响排版，跳过。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package diagram

import (
	"regexp"
	"strings"
)

var (
	relation = regexp.MustCompile(`^([\w$~.,]+)\s*(?:"([^"]*)"\s*)?(<\||\*|o|<)?(--|\.\.)(\|>|\*|o|>)?\s*(?:"([^"]*)"\s*)?([\w$~.,]+)\s*(?::(.*))?$`)
	generic  = regexp.MustCompile(`~([^~]*)~`)
)

type classParser struct {
	g     *graph
	stack []*group
	attrs map[*node][]string
	ops   map[*node][]string
}

func (p *classParser) scope() *group {
	if len(p.stack) == 0 {
		return nil
	}
	return p.stack[len(p.stack)-1]
}

func (p *classParser) class(name string) *node {
	name = strings.TrimSpace(name)
	if i := strings.Index(name, ":::"); i >= 0 {
		name = name[:i]
	}
	label := ""
	if i := strings.Index(name, `["`); i > 0 && strings.HasSuffix(name, `"]`) {
		name, label = name[:i], name[i+2:len(name)-2]
	}
	id := generic.ReplaceAllString(name, "")
	n := p.g.node(id, p.scope())
	if n.shape != shapeClass {
		n.shape = shapeClass
		n.label = generic.ReplaceAllString(name, "<$1>")
	}
	if label != "" {
		n.label = label
	}
	return n
}

// member adds a member line to n: methods are what have parentheses.
func (p *classParser) member(n *node, m string) {
	m = strings.TrimSpace(m)
	if m == "" {
		return
	}
	if strings.HasPrefix(m, "<<") {
		n.italic = "«" + strings.Trim(m, "<> ") + "»"
		return
	}
	m = generic.ReplaceAllString(m, "<$1>")
	m = strings.TrimRight(m, "$*")
	if strings.Contains(m, "(") {
		p.ops[n] = append(p.ops[n], m)
	} else {
		p.attrs[n] = append(p.attrs[n], m)
	}
}

func classHead(m string) headKind {
	switch m {
	case "<|", "|>":
		return headTriangle
	case "*":
		return headDiamond
	case "o":
		return headODiamond
	case "<", ">":
		return headOpen
	}
	return headNone
}

// parseClass parses a class diagram's statements.
func parseClass(body []string) (*graph, error) {
	p := &classParser{g: newGraph("TB"), attrs: map[*node][]string{}, ops: map[*node][]string{}}
	g := p.g
	var open *node
	for _, raw := range body {
		st := strings.TrimSpace(raw)
		if open != nil {
			if st == "}" {
				open = nil
			} else {
				p.member(open, st)
			}
			continue
		}
		switch {
		case st == "" || !strings.HasPrefix(st, "class ") && hasAnyPrefix(st, append(skipped, "cssClass ", "callback ", "link ")):
			continue
		case st == "}":
			if len(p.stack) > 0 {
				p.stack = p.stack[:len(p.stack)-1]
			}
			continue
		case strings.HasPrefix(st, "direction "):
			g.dir = normDir(strings.TrimPrefix(st, "direction "))
			continue
		case strings.HasPrefix(st, "namespace "):
			id := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(st, "namespace "), "{"))
			p.stack = append(p.stack, g.group(id, id, p.scope()))
			continue
		case strings.HasPrefix(st, "note "):
			p.note(strings.TrimSpace(strings.TrimPrefix(st, "note ")))
			continue
		case strings.HasPrefix(st, "<<"):
			if i := strings.Index(st, ">>"); i > 0 {
				p.member(p.class(st[i+2:]), st[:i+2])
			}
			continue
		}
		if strings.HasPrefix(st, "class ") {
			decl := strings.TrimSpace(strings.TrimPrefix(st, "class "))
			brace := strings.HasSuffix(decl, "{")
			decl = strings.TrimSpace(strings.TrimSuffix(decl, "{"))
			if i := strings.Index(decl, "<<"); i > 0 {
				n := p.class(decl[:i])
				p.member(n, decl[i:])
				if brace {
					open = n
				}
				continue
			}
			n := p.class(decl)
			if brace {
				open = n
			}
			continue
		}
		if m := relation.FindStringSubmatch(st); m != nil {
			a, b := p.class(m[1]), p.class(m[7])
			e := g.connect(a.id, b.id, p.scope())
			e.tail, e.head = classHead(m[3]), classHead(m[5])
			if m[4] == ".." {
				e.line = lineDotted
			}
			e.tailTxt, e.headTxt, e.label = m[2], m[6], cleanText(m[8])
			continue
		}
		if name, mem, ok := strings.Cut(st, ":"); ok {
			p.member(p.class(name), mem)
			continue
		}
		p.class(st)
	}
	for _, n := range g.nodes {
		if n.shape == shapeClass {
			n.parts = [][]string{{n.label}, p.attrs[n], p.ops[n]}
		}
	}
	return g, nil
}

// note reads `"text"` or `for Class "text"`.
func (p *classParser) note(st string) {
	g := p.g
	var target *node
	if strings.HasPrefix(st, "for ") {
		name, rest, _ := strings.Cut(strings.TrimPrefix(st, "for "), " ")
		target, st = p.class(name), rest
	}
	n := g.fresh(shapeNote, p.scope())
	n.label = cleanText(strings.TrimSpace(st))
	if target != nil {
		g.edges = append(g.edges, &edge{from: n, to: target, line: lineDotted})
	}
}
