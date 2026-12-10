// INPUT: 流程图、状态图、类图解析出的节点、边、分组与 Measure。
// OUTPUT: graph 模型、按文字量出的节点尺寸、生成的 DOT，以及从 graphviz 结果画出的节点形状、边、箭头与文字。
// POS: 三种图共用的图模型：解析器只管语义，排版交给 graphviz，形状与文字由这里按 Mermaid 的样子画出。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package diagram

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Node shapes, as Mermaid names them.
const (
	shapeRect     = "rect"
	shapeRound    = "round"
	shapeStadium  = "stadium"
	shapeSub      = "subroutine"
	shapeCylinder = "cylinder"
	shapeCircle   = "circle"
	shapeDouble   = "doublecircle"
	shapeDiamond  = "diamond"
	shapeHexagon  = "hexagon"
	shapeLean     = "lean"    // parallelogram
	shapeLeanAlt  = "leanalt" // parallelogram leaning left
	shapeTrap     = "trapezoid"
	shapeTrapAlt  = "trapezoidalt"
	shapeAsym     = "asymmetric"
	shapeStart    = "start" // a state diagram's start: a dot
	shapeEnd      = "end"   // its end: a ringed dot
	shapeBar      = "bar"   // a fork or join
	shapeNote     = "note"
	shapeClass    = "class" // a box of compartments
)

type lineStyle uint8

const (
	lineSolid lineStyle = iota
	lineDotted
	lineThick
	lineHidden
)

type headKind uint8

const (
	headNone headKind = iota
	headArrow
	headOpen // an open arrow: dependencies and associations
	headCircle
	headCross
	headTriangle // a hollow triangle: inheritance and realization
	headDiamond  // a filled diamond: composition
	headODiamond // a hollow diamond: aggregation
)

type node struct {
	key   string
	id    string
	label string
	shape string
	group *group
	// parts are a class's or a described state's compartments: its
	// title, then lines; italic is a class's annotation line.
	parts  [][]string
	italic string
	radius float32 // the corners' of a box of compartments
	w, h   float32
}

type group struct {
	key, id, label string
	parent         *group
	nodes          []*node
	lw, lh         float32
}

type edge struct {
	from, to         *node
	fromGrp, toGrp   *group
	label            string
	headTxt, tailTxt string
	line             lineStyle
	head, tail       headKind
	lw, lh           float32
	hw, hh, tw, th   float32
}

// graph is a diagram of nodes and edges for graphviz to lay out.
type graph struct {
	dir    string
	nodes  []*node
	ids    map[string]*node
	groups []*group
	gids   map[string]*group
	edges  []*edge
	// sameRank are nodes graphviz keeps side by side, as notes by
	// their states.
	sameRank [][2]*node
}

func newGraph(dir string) *graph {
	return &graph{dir: normDir(dir), ids: map[string]*node{}, gids: map[string]*group{}}
}

func normDir(d string) string {
	switch strings.ToUpper(strings.TrimSpace(d)) {
	case "LR":
		return "LR"
	case "RL":
		return "RL"
	case "BT":
		return "BT"
	}
	return "TB"
}

// node returns the node id, made in group g when new.
func (g *graph) node(id string, in *group) *node {
	if n, ok := g.ids[id]; ok {
		return n
	}
	n := &node{key: fmt.Sprintf("n%d", len(g.nodes)), id: id, label: id, shape: shapeRect, group: in}
	g.nodes = append(g.nodes, n)
	g.ids[id] = n
	if in != nil {
		in.nodes = append(in.nodes, n)
	}
	return n
}

// fresh makes a node no statement names, as a start or a note.
func (g *graph) fresh(shape string, in *group) *node {
	n := g.node(fmt.Sprintf("\x00%d", len(g.nodes)), in)
	n.shape, n.label = shape, ""
	return n
}

func (g *graph) group(id, label string, parent *group) *group {
	if gr, ok := g.gids[id]; ok {
		return gr
	}
	gr := &group{key: fmt.Sprintf("cluster_%d", len(g.groups)), id: id, label: label, parent: parent}
	g.groups = append(g.groups, gr)
	g.gids[id] = gr
	return gr
}

// endpoint resolves a name an edge connects: a group's, as a subgraph or
// a composite state, stands for a node inside it.
func (g *graph) endpoint(id string, in *group) (*node, *group) {
	if gr, ok := g.gids[id]; ok {
		if n := g.inside(gr); n != nil {
			return n, gr
		}
	}
	return g.node(id, in), nil
}

func (g *graph) inside(gr *group) *node {
	if len(gr.nodes) > 0 {
		return gr.nodes[0]
	}
	for _, c := range g.groups {
		if c.parent == gr {
			if n := g.inside(c); n != nil {
				return n
			}
		}
	}
	return nil
}

func (g *graph) connect(from, to string, in *group) *edge {
	f, fg := g.endpoint(from, in)
	t, tg := g.endpoint(to, in)
	e := &edge{from: f, to: t, fromGrp: fg, toGrp: tg, head: headArrow}
	g.edges = append(g.edges, e)
	return e
}

const (
	padX     = 15
	padY     = 9
	partPadX = 10
	partPadY = 5
)

// lines splits a label into its lines.
func lines(s string) []string { return strings.Split(s, "\n") }

func measureLines(m Measure, s string, bold bool) (w, h, lh float32) {
	for _, l := range lines(s) {
		lw, l1 := m(l, bold)
		w = max(w, lw)
		h += l1
		lh = l1
	}
	return w, h, lh
}

// size measures the nodes, groups and edge labels.
func (g *graph) size(m Measure) {
	_, one := m("Mg", false)
	for _, n := range g.nodes {
		tw, th, _ := measureLines(m, n.label, false)
		switch n.shape {
		case shapeStart:
			n.w, n.h = 14, 14
		case shapeEnd:
			n.w, n.h = 16, 16
		case shapeBar:
			n.w, n.h = 70, 7
			if g.dir == "LR" || g.dir == "RL" {
				n.w, n.h = 7, 70
			}
		case shapeDiamond:
			if n.label == "" { // a state diagram's choice
				n.w, n.h = 22, 22
			} else {
				s := max(tw+th+2*padX, 40)
				n.w, n.h = s, max(th+tw/2+padY*2, s*0.6)
			}
		case shapeCircle, shapeDouble:
			s := float32(math.Hypot(float64(tw), float64(th))) + 2*padY
			if n.shape == shapeDouble {
				s += 10
			}
			n.w, n.h = s, s
		case shapeHexagon:
			n.w, n.h = tw+th+2*padX, th+2*padY
		case shapeLean, shapeLeanAlt, shapeTrap, shapeTrapAlt:
			n.w, n.h = tw+th*1.6+2*padX, th+2*padY
		case shapeCylinder:
			n.w, n.h = tw+2*padX, th+2*padY+16
		case shapeClass:
			n.w, n.h = 0, 0
			for i, part := range n.parts {
				pw, ph := float32(0), float32(2*partPadY)
				if i == 0 && n.italic != "" {
					w, h := m(n.italic, false)
					pw, ph = w, ph+h
				}
				for _, l := range part {
					w, h := m(l, i == 0)
					pw, ph = max(pw, w), ph+h
				}
				if len(part) == 0 && i > 0 {
					ph = 2 * partPadY
				}
				n.w, n.h = max(n.w, pw+2*partPadX), n.h+ph
			}
			n.w = max(n.w, 80)
		case shapeNote:
			n.w, n.h = tw+2*partPadX, th+2*partPadY
		default:
			n.w, n.h = max(tw+2*padX, 40), max(th+2*padY, one+2*padY)
			if n.shape == shapeSub {
				n.w += 16
			}
			if n.shape == shapeStadium {
				n.w += n.h / 2
			}
		}
	}
	for _, gr := range g.groups {
		if gr.label != "" {
			w, h, _ := measureLines(m, gr.label, false)
			gr.lw, gr.lh = w+8, h+6
		}
	}
	for _, e := range g.edges {
		if e.label != "" {
			w, h, _ := measureLines(m, e.label, false)
			e.lw, e.lh = w+8, h+4
		}
		if e.headTxt != "" {
			w, h := m(e.headTxt, false)
			e.hw, e.hh = w+4, h
		}
		if e.tailTxt != "" {
			w, h := m(e.tailTxt, false)
			e.tw, e.th = w+4, h
		}
	}
}

// box is an HTML label that takes w × h points and shows nothing: the
// diagram draws its own texts where graphviz leaves room for them.
func box(w, h float32) string {
	return fmt.Sprintf(`<<TABLE BORDER="0" CELLBORDER="0" CELLSPACING="0" CELLPADDING="0"><TR><TD FIXEDSIZE="TRUE" WIDTH="%d" HEIGHT="%d"></TD></TR></TABLE>>`,
		int(math.Ceil(float64(w))), int(math.Ceil(float64(h))))
}

func inches(v float32) string { return fmt.Sprintf("%.3f", v/72) }

// gvShape is the graphviz shape whose outline edges end on.
func gvShape(s string) string {
	switch s {
	case shapeCircle, shapeStart:
		return "circle"
	case shapeDouble, shapeEnd:
		return "doublecircle"
	case shapeDiamond:
		return "diamond"
	case shapeHexagon:
		return "hexagon"
	case shapeLean, shapeLeanAlt:
		return "parallelogram"
	case shapeTrap, shapeTrapAlt:
		return "trapezium"
	case shapeCylinder:
		return "cylinder"
	}
	return "box"
}

func arrow(h headKind) string {
	switch h {
	case headArrow:
		return "normal"
	case headOpen:
		return "vee"
	case headCircle:
		return "dot"
	case headTriangle:
		return "empty"
	case headDiamond:
		return "diamond"
	case headODiamond:
		return "odiamond"
	}
	return "none"
}

// dot writes the graph for graphviz.
func (g *graph) dot() string {
	var b strings.Builder
	fmt.Fprintf(&b, "digraph G {\ngraph [rankdir=%s nodesep=0.6 ranksep=0.6 compound=true pad=0.1 fontsize=1];\n", g.dir)
	b.WriteString("node [fixedsize=true label=\"\" margin=0];\nedge [arrowsize=0.7];\n")
	var write func(gr *group, depth int)
	writeNode := func(n *node) {
		extra := ""
		if n.shape == shapeTrapAlt {
			extra = " orientation=180"
		}
		fmt.Fprintf(&b, "%s [id=%q shape=%s width=%s height=%s%s];\n", n.key, n.key, gvShape(n.shape), inches(n.w), inches(n.h), extra)
	}
	write = func(gr *group, depth int) {
		fmt.Fprintf(&b, "subgraph %s {\nid=%q margin=12;\n", gr.key, gr.key)
		if gr.label != "" {
			fmt.Fprintf(&b, "label=%s;\n", box(gr.lw, gr.lh))
		}
		for _, n := range gr.nodes {
			writeNode(n)
		}
		for _, c := range g.groups {
			if c.parent == gr {
				write(c, depth+1)
			}
		}
		b.WriteString("}\n")
	}
	for _, n := range g.nodes {
		if n.group == nil {
			writeNode(n)
		}
	}
	for _, gr := range g.groups {
		if gr.parent == nil {
			write(gr, 0)
		}
	}
	for _, p := range g.sameRank {
		fmt.Fprintf(&b, "{rank=same; %s; %s}\n", p[0].key, p[1].key)
	}
	for i, e := range g.edges {
		attrs := []string{fmt.Sprintf("id=\"e%d\"", i), "dir=both", "arrowhead=" + arrow(e.head), "arrowtail=" + arrow(e.tail)}
		if e.head == headCross {
			attrs[2] = "arrowhead=none"
		}
		if e.tail == headCross {
			attrs[3] = "arrowtail=none"
		}
		switch e.line {
		case lineDotted:
			attrs = append(attrs, "style=dashed")
		case lineThick:
			attrs = append(attrs, "style=bold")
		case lineHidden:
			attrs = append(attrs, "style=invis")
		}
		if e.label != "" {
			attrs = append(attrs, "label="+box(e.lw, e.lh))
		}
		if e.headTxt != "" {
			attrs = append(attrs, "headlabel="+box(e.hw, e.hh))
		}
		if e.tailTxt != "" {
			attrs = append(attrs, "taillabel="+box(e.tw, e.th))
		}
		if e.toGrp != nil && !within(e.from, e.toGrp) {
			attrs = append(attrs, "lhead="+e.toGrp.key)
		}
		if e.fromGrp != nil && !within(e.to, e.fromGrp) {
			attrs = append(attrs, "ltail="+e.fromGrp.key)
		}
		if e.from == e.to && (e.fromGrp != nil || e.toGrp != nil) {
			continue
		}
		fmt.Fprintf(&b, "%s -> %s [%s];\n", e.from.key, e.to.key, strings.Join(attrs, " "))
	}
	b.WriteString("}\n")
	return b.String()
}

// mergeGroups makes the edges of a node named as a group, named before
// the group was, the group's, and drops the node.
func (g *graph) mergeGroups() {
	drop := map[*node]bool{}
	for _, gr := range g.groups {
		n, ok := g.ids[gr.id]
		if !ok || n.group == gr {
			continue
		}
		in := g.inside(gr)
		if in == nil || in == n {
			continue
		}
		for _, e := range g.edges {
			if e.from == n {
				e.from, e.fromGrp = in, gr
			}
			if e.to == n {
				e.to, e.toGrp = in, gr
			}
		}
		drop[n] = true
	}
	if len(drop) == 0 {
		return
	}
	keep := g.nodes[:0]
	for _, n := range g.nodes {
		if !drop[n] {
			keep = append(keep, n)
		} else if n.group != nil {
			n.group.nodes = slices.DeleteFunc(n.group.nodes, func(o *node) bool { return o == n })
		}
	}
	g.nodes = keep
}

// within reports whether n is in gr or a group inside it.
func within(n *node, gr *group) bool {
	for c := n.group; c != nil; c = c.parent {
		if c == gr {
			return true
		}
	}
	return false
}

// layout lays the graph out with graphviz and draws it.
func (g *graph) layout(m Measure) (*Diagram, error) {
	g.mergeGroups()
	if len(g.nodes) == 0 {
		return nil, fmt.Errorf("no nodes")
	}
	g.size(m)
	res, err := render(g.dot())
	if err != nil {
		return nil, err
	}
	f, w, err := newFrame(res.BB)
	if err != nil {
		return nil, err
	}
	d := &Diagram{Width: w, Height: f.h}
	objs := map[string]xobject{}
	for _, o := range res.Objects {
		key := o.ID
		if key == "" {
			key = o.Name
		}
		objs[key] = o
	}
	for _, gr := range g.groups {
		o, ok := objs[gr.key]
		if !ok {
			continue
		}
		v := floats(o.BB)
		if len(v) != 4 {
			continue
		}
		a, c := f.pt(v[0], v[3]), f.pt(v[2], v[1])
		d.Shapes = append(d.Shapes, roundRect(a.X, a.Y, c.X-a.X, c.Y-a.Y, 4, RoleCluster))
		if p, ok := f.at(o.LP); ok && gr.label != "" {
			d.text(m, gr.label, p.X, p.Y, RoleCluster, false)
		}
	}
	for _, n := range g.nodes {
		o, ok := objs[n.key]
		if !ok {
			continue
		}
		c, ok := f.at(o.Pos)
		if !ok {
			continue
		}
		g.drawNode(d, m, n, c, f.shapes(o.Draw, RoleNode, false))
	}
	edges := map[string]xedge{}
	for _, e := range res.Edges {
		edges[e.ID] = e
	}
	for i, e := range g.edges {
		x, ok := edges[fmt.Sprintf("e%d", i)]
		if !ok || e.line == lineHidden {
			continue
		}
		line := f.shapes(x.Draw, RoleEdge, false)
		for j := range line {
			line[j].Dash, line[j].Bold = e.line == lineDotted, e.line == lineThick
		}
		d.Shapes = append(d.Shapes, line...)
		for _, h := range [][]xop{x.HDraw, x.TDraw} {
			heads := f.shapes(h, RoleEdge, false)
			for j := range heads {
				heads[j].Dash = false
			}
			d.Shapes = append(d.Shapes, heads...)
		}
		if len(line) > 0 && line[0].Curve && len(line[0].Path) >= 4 {
			p := line[0].Path
			if e.head == headCross {
				d.Shapes = append(d.Shapes, cross(p[len(p)-1], p[len(p)-2])...)
			}
			if e.tail == headCross {
				d.Shapes = append(d.Shapes, cross(p[0], p[1])...)
			}
		}
		if p, ok := f.at(x.LP); ok && e.label != "" {
			d.text(m, e.label, p.X, p.Y, RoleEdge, true)
		}
		if p, ok := f.at(x.HeadLP); ok && e.headTxt != "" {
			d.text(m, e.headTxt, p.X, p.Y, RoleEdge, false)
		}
		if p, ok := f.at(x.TailLP); ok && e.tailTxt != "" {
			d.text(m, e.tailTxt, p.X, p.Y, RoleEdge, false)
		}
	}
	return d, nil
}

// text adds s's lines centered on (x, y).
func (d *Diagram) text(m Measure, s string, x, y float32, role Role, boxed bool) {
	ls := lines(s)
	_, h, lh := measureLines(m, s, false)
	top := y - h/2
	for i, l := range ls {
		d.Labels = append(d.Labels, Label{Text: l, X: x, Y: top + lh*(float32(i)+0.5), Role: role, Box: boxed})
	}
}

// drawNode draws n around its center c: in Mermaid's shapes where
// graphviz's outline differs, else graphviz's own.
func (g *graph) drawNode(d *Diagram, m Measure, n *node, c Point, outline []Shape) {
	x, y, w, h := c.X-n.w/2, c.Y-n.h/2, n.w, n.h
	role := RoleNode
	if n.shape == shapeNote {
		role = RoleNote
	}
	switch n.shape {
	case shapeRect, shapeNote:
		d.Shapes = append(d.Shapes, roundRect(x, y, w, h, 0, role))
	case shapeClass:
		d.Shapes = append(d.Shapes, roundRect(x, y, w, h, n.radius, role))
	case shapeRound:
		d.Shapes = append(d.Shapes, roundRect(x, y, w, h, 5, role))
	case shapeStadium:
		d.Shapes = append(d.Shapes, roundRect(x, y, w, h, h/2, role))
	case shapeSub:
		d.Shapes = append(d.Shapes, roundRect(x, y, w, h, 0, role),
			Shape{Role: role, Path: []Point{{x + 8, y}, {x + 8, y + h}}},
			Shape{Role: role, Path: []Point{{x + w - 8, y}, {x + w - 8, y + h}}})
	case shapeAsym:
		d.Shapes = append(d.Shapes, Shape{Role: role, Closed: true, Path: []Point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}, {x + h/2, y + h/2}}})
	case shapeStart:
		sh := ellipse(c.X, c.Y, w/2, h/2)
		sh.Role, sh.Solid = RoleEdge, true
		d.Shapes = append(d.Shapes, sh)
	case shapeEnd:
		ring := ellipse(c.X, c.Y, w/2, h/2)
		ring.Role = RoleEdge
		dot := ellipse(c.X, c.Y, w/2-3.5, h/2-3.5)
		dot.Role, dot.Solid = RoleEdge, true
		d.Shapes = append(d.Shapes, ring, dot)
	case shapeBar:
		sh := roundRect(x, y, w, h, 2, RoleEdge)
		sh.Solid = true
		d.Shapes = append(d.Shapes, sh)
	case shapeLean, shapeLeanAlt, shapeTrap, shapeTrapAlt:
		s := h * 0.6
		var p []Point
		switch n.shape {
		case shapeLean:
			p = []Point{{x + s, y}, {x + w, y}, {x + w - s, y + h}, {x, y + h}}
		case shapeLeanAlt:
			p = []Point{{x, y}, {x + w - s, y}, {x + w, y + h}, {x + s, y + h}}
		case shapeTrap:
			p = []Point{{x + s, y}, {x + w - s, y}, {x + w, y + h}, {x, y + h}}
		default:
			p = []Point{{x, y}, {x + w, y}, {x + w - s, y + h}, {x + s, y + h}}
		}
		d.Shapes = append(d.Shapes, Shape{Role: role, Closed: true, Path: p})
	default:
		for i := range outline {
			outline[i].Closed = outline[i].Closed || outline[i].Curve
		}
		d.Shapes = append(d.Shapes, outline...)
	}
	if n.shape == shapeClass {
		g.drawParts(d, m, n, x, y, w)
		return
	}
	if n.label != "" {
		ty := c.Y
		if n.shape == shapeCylinder {
			ty += 4
		}
		d.text(m, n.label, c.X, ty, role, false)
	}
}

// drawParts draws a class's compartments: the title centered, the
// members left aligned, a line between them.
func (g *graph) drawParts(d *Diagram, m Measure, n *node, x, y, w float32) {
	top := y
	for i, part := range n.parts {
		if i > 0 {
			d.Shapes = append(d.Shapes, Shape{Role: RoleNode, Path: []Point{{x, top}, {x + w, top}}})
		}
		top += partPadY
		if i == 0 && n.italic != "" {
			_, h := m(n.italic, false)
			d.Labels = append(d.Labels, Label{Text: n.italic, X: x + w/2, Y: top + h/2, Role: RoleNode, Italic: true})
			top += h
		}
		for _, l := range part {
			_, h := m(l, i == 0)
			lb := Label{Text: l, X: x + partPadX, Y: top + h/2, Left: true, Role: RoleNode, Bold: i == 0}
			if i == 0 {
				lb.X, lb.Left = x+w/2, false
			}
			d.Labels = append(d.Labels, lb)
			top += h
		}
		top += partPadY
	}
}

// roundRect is the closed outline of a rectangle with corners of radius r.
func roundRect(x, y, w, h, r float32, role Role) Shape {
	r = min(r, w/2, h/2)
	if r <= 0 {
		return Shape{Role: role, Closed: true, Path: []Point{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}}
	}
	const k = 0.5522848
	kr := r * k
	return Shape{Role: role, Closed: true, Curve: true, Path: []Point{
		{x + r, y},
		{x + r, y}, {x + w - r, y}, {x + w - r, y},
		{x + w - r + kr, y}, {x + w, y + r - kr}, {x + w, y + r},
		{x + w, y + r}, {x + w, y + h - r}, {x + w, y + h - r},
		{x + w, y + h - r + kr}, {x + w - r + kr, y + h}, {x + w - r, y + h},
		{x + w - r, y + h}, {x + r, y + h}, {x + r, y + h},
		{x + r - kr, y + h}, {x, y + h - r + kr}, {x, y + h - r},
		{x, y + h - r}, {x, y + r}, {x, y + r},
		{x, y + r - kr}, {x + r - kr, y}, {x + r, y},
	}}
}

// cross is the × Mermaid ends an edge with at end, coming from from.
func cross(end, from Point) []Shape {
	l := dist(end, from)
	if l == 0 {
		return nil
	}
	ux, uy := (end.X-from.X)/l, (end.Y-from.Y)/l
	cx, cy := end.X-ux*5, end.Y-uy*5
	const s = 4
	return []Shape{
		{Role: RoleEdge, Bold: true, Path: []Point{{cx - s*(ux-uy), cy - s*(uy+ux)}, {cx + s*(ux-uy), cy + s*(uy+ux)}}},
		{Role: RoleEdge, Bold: true, Path: []Point{{cx - s*(ux+uy), cy - s*(uy-ux)}, {cx + s*(ux+uy), cy + s*(uy-ux)}}},
	}
}
