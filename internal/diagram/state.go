// INPUT: Mermaid stateDiagram / stateDiagram-v2 的语句行。
// OUTPUT: parseState 解析出的 graph：状态与描述、起止点（每个复合状态各一对）、转换与文字、复合状态分组、choice / fork / join、注释。
// POS: Mermaid 状态图的解析；并发分隔线 -- 与样式语句不影响排版，跳过。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package diagram

import (
	"strings"
)

type stateParser struct {
	g     *graph
	stack []*group
	descs map[*node][]string
}

func (p *stateParser) scope() *group {
	if len(p.stack) == 0 {
		return nil
	}
	return p.stack[len(p.stack)-1]
}

// state returns the state a statement names, [*] the scope's start when
// it is where a transition comes from, its end where it goes.
func (p *stateParser) state(name string, from bool) string {
	name = strings.TrimSpace(name)
	if i := strings.Index(name, ":::"); i >= 0 {
		name = strings.TrimSpace(name[:i])
	}
	if name != "[*]" {
		p.g.node(name, p.scope())
		return name
	}
	key, shape := "\x02start", shapeStart
	if !from {
		key, shape = "\x02end", shapeEnd
	}
	if s := p.scope(); s != nil {
		key += "/" + s.id
	}
	n := p.g.node(key, p.scope())
	n.shape, n.label = shape, ""
	return key
}

// parseState parses a state diagram's statements.
func parseState(body []string) (*graph, error) {
	p := &stateParser{g: newGraph("TB"), descs: map[*node][]string{}}
	g := p.g
	for i := 0; i < len(body); i++ {
		st := strings.TrimSpace(body[i])
		switch {
		case st == "" || st == "--" || hasAnyPrefix(st, skipped):
			continue
		case st == "}":
			if len(p.stack) > 0 {
				p.stack = p.stack[:len(p.stack)-1]
			}
			continue
		case strings.HasPrefix(st, "direction "):
			if p.scope() == nil {
				g.dir = normDir(strings.TrimPrefix(st, "direction "))
			}
			continue
		case strings.HasPrefix(st, "note "):
			i = p.note(st, body, i)
			continue
		case strings.HasPrefix(st, "state "):
			p.declare(strings.TrimSpace(strings.TrimPrefix(st, "state ")))
			continue
		}
		if from, rest, ok := strings.Cut(st, "-->"); ok {
			to, label, _ := strings.Cut(rest, ":")
			a, b := p.state(from, true), p.state(to, false)
			e := g.connect(a, b, p.scope())
			e.label = cleanText(label)
			continue
		}
		if name, desc, ok := strings.Cut(st, ":"); ok {
			n := g.node(p.state(name, true), p.scope())
			p.descs[n] = append(p.descs[n], cleanText(desc))
			continue
		}
		p.state(st, true)
	}
	for n, ds := range p.descs {
		n.shape, n.parts, n.radius = shapeClass, [][]string{{n.label}, ds}, 5
	}
	for _, n := range g.nodes {
		if n.shape == shapeRect {
			n.shape = shapeRound
		}
	}
	return g, nil
}

// declare reads what follows "state": an alias, a stereotype or the
// opening of a composite state.
func (p *stateParser) declare(st string) {
	g := p.g
	open := strings.HasSuffix(st, "{")
	st = strings.TrimSpace(strings.TrimSuffix(st, "{"))
	id, label := st, ""
	if strings.HasPrefix(st, `"`) {
		if q, alias, ok := strings.Cut(st[1:], `"`); ok {
			label = q
			id = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(alias), "as"))
		}
	} else if a, b, ok := strings.Cut(st, " as "); ok {
		id, label = strings.TrimSpace(a), cleanText(b)
	}
	stereo := ""
	if i := strings.Index(id, "<<"); i >= 0 {
		stereo = strings.Trim(strings.TrimSpace(id[i:]), "<>")
		id = strings.TrimSpace(id[:i])
	}
	if open {
		if label == "" {
			label = id
		}
		p.stack = append(p.stack, g.group(id, cleanText(label), p.scope()))
		return
	}
	n := g.node(p.state(id, true), p.scope())
	if label != "" {
		n.label = cleanText(label)
	}
	switch stereo {
	case "choice":
		n.shape, n.label = shapeDiamond, ""
	case "fork", "join":
		n.shape, n.label = shapeBar, ""
	}
}

// note reads a note on a state, of one line or up to "end note", from
// line i, and returns the last line it read.
func (p *stateParser) note(st string, body []string, i int) int {
	g := p.g
	head, text, one := strings.Cut(st, ":")
	f := strings.Fields(head)
	if !one {
		var ls []string
		for i++; i < len(body) && strings.TrimSpace(body[i]) != "end note"; i++ {
			ls = append(ls, strings.TrimSpace(body[i]))
		}
		text = strings.Join(ls, "\n")
	}
	if len(f) < 4 || f[2] != "of" {
		return i
	}
	target := g.node(p.state(strings.Join(f[3:], " "), true), p.scope())
	n := g.fresh(shapeNote, target.group)
	n.label = cleanText(text)
	e := &edge{from: target, to: n, line: lineDotted}
	if f[1] == "left" {
		e.from, e.to = n, target
	}
	g.edges = append(g.edges, e)
	if target.group == nil {
		g.sameRank = append(g.sameRank, [2]*node{target, n})
	}
	return i
}
