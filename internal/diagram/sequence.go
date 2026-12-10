// INPUT: Mermaid sequenceDiagram 的语句行与 Measure。
// OUTPUT: parseSequence 解析出的参与者、消息、注释、激活、loop / alt / opt / par / critical / break / rect 区块与自动编号；layout 自行排出的 Diagram。
// POS: Mermaid 时序图的解析与排版（不经 graphviz）：参与者按消息文字留出间距，自上而下逐条排列，上下各画一排参与者。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package diagram

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	message = regexp.MustCompile(`^(.+?)\s*(<<-->>|<<->>|-->>|->>|-->|->|--x|-x|--\)|-\))\s*([+-]?)\s*([^:]+?)\s*(?::\s*(.*))?$`)
	noteRe  = regexp.MustCompile(`(?i)^note\s+(right of|left of|over)\s+([^:]+?)\s*:\s*(.*)$`)
)

type participant struct {
	id, label string
	actor     bool
	x, w, h   float32
	active    []float32 // where the open activations start
}

type seqKind uint8

const (
	evMessage seqKind = iota
	evNote
	evOpen  // a block: loop, alt, opt, par, critical, break, rect
	evElse  // else, and, option
	evClose // end
	evActivate
	evDeactivate
)

type seqEvent struct {
	kind     seqKind
	from, to int // participants; a note's span
	text     string
	block    string // the block's keyword
	dashed   bool
	head     headKind
	both     bool
	act      byte // '+' activates to, '-' deactivates from
	side     string
}

type sequence struct {
	parts  []*participant
	ids    map[string]int
	events []seqEvent
	number bool
	back   []Shape // the rect blocks' backgrounds, under everything
}

func (s *sequence) part(name string) int {
	name = strings.TrimSpace(name)
	if i, ok := s.ids[name]; ok {
		return i
	}
	s.parts = append(s.parts, &participant{id: name, label: name})
	s.ids[name] = len(s.parts) - 1
	return len(s.parts) - 1
}

var blockWords = map[string]bool{"loop": true, "alt": true, "opt": true, "par": true, "critical": true, "break": true, "rect": true}

// parseSequence parses a sequence diagram's statements.
func parseSequence(body []string) (*sequence, error) {
	s := &sequence{ids: map[string]int{}}
	var boxes []bool // the open blocks: true for a box of participants, drawn as nothing
	for i := 0; i < len(body); i++ {
		st := strings.TrimSpace(body[i])
		word, rest, _ := strings.Cut(st, " ")
		rest = strings.TrimSpace(rest)
		switch strings.ToLower(word) {
		case "participant", "actor":
			id, label, ok := strings.Cut(rest, " as ")
			p := s.parts[s.part(id)]
			if ok {
				p.label = cleanText(label)
			}
			p.actor = strings.EqualFold(word, "actor")
			continue
		case "create":
			body[i] = rest
			i--
			continue
		case "destroy", "title", "accTitle", "accDescr", "link", "links", "properties", "details":
			continue
		case "autonumber":
			s.number = true
			continue
		case "activate", "deactivate":
			k := evActivate
			if strings.EqualFold(word, "deactivate") {
				k = evDeactivate
			}
			s.events = append(s.events, seqEvent{kind: k, from: s.part(rest)})
			continue
		case "box":
			boxes = append(boxes, true)
			continue
		case "else", "and", "option":
			s.events = append(s.events, seqEvent{kind: evElse, text: cleanText(rest)})
			continue
		case "end":
			if len(boxes) > 0 {
				box := boxes[len(boxes)-1]
				boxes = boxes[:len(boxes)-1]
				if box {
					continue
				}
			}
			s.events = append(s.events, seqEvent{kind: evClose})
			continue
		}
		if blockWords[strings.ToLower(word)] {
			boxes = append(boxes, false)
			text := cleanText(rest)
			if strings.EqualFold(word, "rect") {
				text = ""
			}
			s.events = append(s.events, seqEvent{kind: evOpen, block: strings.ToLower(word), text: text})
			continue
		}
		if m := noteRe.FindStringSubmatch(st); m != nil {
			a, b, _ := strings.Cut(m[2], ",")
			e := seqEvent{kind: evNote, side: strings.ToLower(m[1]), text: cleanText(m[3]), from: s.part(a)}
			e.to = e.from
			if b != "" {
				e.to = s.part(b)
			}
			s.events = append(s.events, e)
			continue
		}
		if m := message.FindStringSubmatch(st); m != nil {
			e := seqEvent{kind: evMessage, from: s.part(m[1]), to: s.part(m[4]), text: cleanText(m[5])}
			arrow := m[2]
			e.both = strings.HasPrefix(arrow, "<<")
			e.dashed = strings.Contains(strings.TrimPrefix(arrow, "<<"), "--")
			switch {
			case strings.HasSuffix(arrow, ">>"):
				e.head = headArrow
			case strings.HasSuffix(arrow, "x"):
				e.head = headCross
			case strings.HasSuffix(arrow, ")"):
				e.head = headOpen
			}
			if m[3] != "" {
				e.act = m[3][0]
			}
			s.events = append(s.events, e)
			continue
		}
		return nil, fmt.Errorf("cannot read %q", st)
	}
	if len(s.parts) == 0 {
		return nil, fmt.Errorf("no participants")
	}
	return s, nil
}

const (
	seqGap      = 40 // between participant boxes
	seqTextGap  = 24 // around a message's text
	seqActor    = 44 // a stick figure's height
	seqActWidth = 10
	seqNotePad  = 8
	seqFramePad = 10
)

// span is a horizontal extent a block's frame takes in.
type span struct{ l, r float32 }

func (sp *span) add(l, r float32) {
	if sp.r < sp.l {
		*sp = span{l, r}
		return
	}
	sp.l, sp.r = min(sp.l, l), max(sp.r, r)
}

// openBlock is a block being laid out: its top, separators and extent.
type openBlock struct {
	ev    seqEvent
	top   float32
	elses []struct {
		y    float32
		text string
	}
	sp span
}

// layout lays the sequence out.
func (s *sequence) layout(m Measure) *Diagram {
	d := &Diagram{}
	_, lineH := m("Mg", false)
	textW := func(t string) float32 { w, _, _ := measureLines(m, t, false); return w }
	textH := func(t string) float32 { _, h, _ := measureLines(m, t, false); return h }

	// The participants' boxes, then the gaps their messages and notes
	// need between them.
	boxH := float32(0)
	for _, p := range s.parts {
		p.w, p.h = max(textW(p.label)+30, 90), textH(p.label)+20
		if p.actor {
			p.h = seqActor + textH(p.label) + 6
		}
		boxH = max(boxH, p.h)
	}
	need := make([]map[int]float32, len(s.parts))
	for i := range need {
		need[i] = map[int]float32{}
	}
	want := func(i, j int, w float32) {
		if i > j {
			i, j = j, i
		}
		need[j][i] = max(need[j][i], w)
	}
	n := 0
	for _, e := range s.events {
		switch e.kind {
		case evMessage:
			if s.number {
				n++
				e.text = fmt.Sprintf("%d. %s", n, e.text)
			}
			w := textW(e.text) + seqTextGap
			if e.from == e.to {
				if e.from+1 < len(s.parts) {
					want(e.from, e.from+1, w+40)
				}
			} else {
				want(e.from, e.to, w)
			}
		case evNote:
			w := textW(e.text) + 2*seqNotePad + 16
			switch e.side {
			case "right of":
				if e.from+1 < len(s.parts) {
					want(e.from, e.from+1, w)
				}
			case "left of":
				if e.from > 0 {
					want(e.from-1, e.from, w)
				}
			}
		}
	}
	for j, p := range s.parts {
		if j == 0 {
			p.x = p.w / 2
			continue
		}
		prev := s.parts[j-1]
		p.x = prev.x + prev.w/2 + seqGap + p.w/2
		for i, w := range need[j] {
			p.x = max(p.x, s.parts[i].x+w)
		}
	}

	// The events from the top down.
	y := boxH + 16
	var blocks []*openBlock
	var acts []Shape
	n = 0
	addSpan := func(l, r float32) {
		for _, b := range blocks {
			b.sp.add(l, r)
		}
	}
	activeEdge := func(i int, toward float32) float32 {
		p := s.parts[i]
		k := len(p.active)
		if k == 0 {
			return p.x
		}
		off := float32(k-1)*seqActWidth/2 + seqActWidth/2
		if toward < p.x {
			return p.x - seqActWidth/2
		}
		return p.x + off
	}
	closeAct := func(i int, at float32) {
		p := s.parts[i]
		if len(p.active) == 0 {
			return
		}
		k := len(p.active) - 1
		top := p.active[k]
		p.active = p.active[:k]
		x := p.x - seqActWidth/2 + float32(k)*seqActWidth/2
		acts = append(acts, roundRect(x, top, seqActWidth, max(at-top, 8), 0, RoleActivation))
	}
	for _, e := range s.events {
		switch e.kind {
		case evMessage:
			if s.number {
				n++
				e.text = fmt.Sprintf("%d. %s", n, e.text)
			}
			a, b := s.parts[e.from], s.parts[e.to]
			th := float32(0)
			if e.text != "" {
				th = textH(e.text)
			}
			if e.from == e.to {
				y += th + 6
				if e.text != "" {
					for k, l := range lines(e.text) {
						d.Labels = append(d.Labels, Label{Text: l, X: a.x + 8, Y: y - th - 2 + lineH*(float32(k)+0.5), Left: true, Role: RoleEdge})
					}
				}
				x := activeEdge(e.from, a.x+1)
				path := []Point{{x, y}, {x + 34, y}, {x + 34, y + 22}, {x, y + 22}}
				d.Shapes = append(d.Shapes, Shape{Role: RoleEdge, Path: path, Dash: e.dashed})
				d.Shapes = append(d.Shapes, seqHead(e.head, Point{x, y + 22}, -1)...)
				addSpan(a.x, x+44+textW(e.text))
				y += 22
			} else {
				y += th + 6
				x1, x2 := activeEdge(e.from, b.x), activeEdge(e.to, a.x)
				if e.text != "" {
					for k, l := range lines(e.text) {
						d.Labels = append(d.Labels, Label{Text: l, X: (a.x + b.x) / 2, Y: y - th - 2 + lineH*(float32(k)+0.5), Role: RoleEdge})
					}
				}
				dir := float32(1)
				if x2 < x1 {
					dir = -1
				}
				d.Shapes = append(d.Shapes, Shape{Role: RoleEdge, Path: []Point{{x1, y}, {x2, y}}, Dash: e.dashed})
				d.Shapes = append(d.Shapes, seqHead(e.head, Point{x2, y}, dir)...)
				if e.both {
					d.Shapes = append(d.Shapes, seqHead(e.head, Point{x1, y}, -dir)...)
				}
				addSpan(min(a.x, b.x), max(a.x, b.x))
			}
			switch e.act {
			case '+':
				s.parts[e.to].active = append(s.parts[e.to].active, y)
			case '-':
				closeAct(e.from, y)
			}
			y += 14
		case evActivate:
			s.parts[e.from].active = append(s.parts[e.from].active, y-8)
		case evDeactivate:
			closeAct(e.from, y-8)
		case evNote:
			a, b := s.parts[e.from], s.parts[e.to]
			th := textH(e.text)
			w := textW(e.text) + 2*seqNotePad
			h := th + 2*seqNotePad - 4
			var x float32
			switch e.side {
			case "right of":
				x = a.x + seqActWidth/2 + 6
			case "left of":
				x = a.x - seqActWidth/2 - 6 - w
			default:
				l, r := min(a.x, b.x), max(a.x, b.x)
				if l != r {
					l, r = l-a.w/4, r+b.w/4
				}
				w = max(w, r-l)
				x = (l+r)/2 - w/2
			}
			y += 4
			d.Shapes = append(d.Shapes, roundRect(x, y, w, h, 0, RoleNote))
			for k, l := range lines(e.text) {
				d.Labels = append(d.Labels, Label{Text: l, X: x + w/2, Y: y + seqNotePad - 2 + lineH*(float32(k)+0.5), Role: RoleNote})
			}
			addSpan(x, x+w)
			y += h + 10
		case evOpen:
			y += 6
			blocks = append(blocks, &openBlock{ev: e, top: y, sp: span{1, 0}})
			if e.block != "rect" {
				y += lineH + 10
			}
		case evElse:
			if len(blocks) == 0 {
				continue
			}
			b := blocks[len(blocks)-1]
			y += 2
			b.elses = append(b.elses, struct {
				y    float32
				text string
			}{y, e.text})
			y += lineH + 8
		case evClose:
			if len(blocks) == 0 {
				continue
			}
			b := blocks[len(blocks)-1]
			blocks = blocks[:len(blocks)-1]
			y += 4
			sp := s.frame(d, m, b, y)
			addSpan(sp.l, sp.r)
			y += 6
		}
	}
	for len(blocks) > 0 {
		b := blocks[len(blocks)-1]
		blocks = blocks[:len(blocks)-1]
		sp := s.frame(d, m, b, y)
		addSpan(sp.l, sp.r)
	}
	for i, p := range s.parts {
		for len(p.active) > 0 {
			closeAct(i, y)
		}
	}
	bottom := y + 8

	// Lifelines and activations under the messages, the boxes above and
	// below.
	var under []Shape
	for _, p := range s.parts {
		under = append(under, Shape{Role: RoleFrame, Path: []Point{{p.x, boxH}, {p.x, bottom}}})
	}
	under = append(under, acts...)
	for _, top := range []float32{0, bottom} {
		for _, p := range s.parts {
			s.drawPart(d, &under, m, p, top+boxH-p.h)
		}
	}
	d.Shapes = append(append(s.back, under...), d.Shapes...)
	d.fit(m, bottom+boxH)
	return d
}

// frame draws a closed block, its border, keyword tag and conditions,
// and returns its extent, which the blocks around it take in.
func (s *sequence) frame(d *Diagram, m Measure, b *openBlock, bottom float32) span {
	sp := b.sp
	if sp.r < sp.l {
		sp = span{s.parts[0].x, s.parts[len(s.parts)-1].x}
	}
	l, r := sp.l-seqFramePad-6, sp.r+seqFramePad+6
	if b.ev.block == "rect" {
		s.back = append(s.back, roundRect(l, b.top, r-l, bottom-b.top, 0, RoleCluster))
		return span{l, r}
	}
	tag, tagH := m(b.ev.block, true)
	tagW := tag + 20
	tagH += 6
	cond := ""
	if b.ev.text != "" {
		cond = "[" + b.ev.text + "]"
	}
	r = max(r, l+tagW+textOnly(m, cond)+24)
	d.Shapes = append(d.Shapes,
		Shape{Role: RoleFrame, Closed: true, Path: []Point{{l, b.top}, {r, b.top}, {r, bottom}, {l, bottom}}},
		Shape{Role: RoleNode, Closed: true, Path: []Point{{l, b.top}, {l + tagW, b.top}, {l + tagW, b.top + tagH - 6}, {l + tagW - 7, b.top + tagH}, {l, b.top + tagH}}})
	d.Labels = append(d.Labels, Label{Text: b.ev.block, X: l + tagW/2 - 3, Y: b.top + tagH/2, Role: RoleNode, Bold: true})
	if cond != "" {
		d.Labels = append(d.Labels, Label{Text: cond, X: (l + tagW + r) / 2, Y: b.top + tagH/2, Role: RoleFrame})
	}
	for _, e := range b.elses {
		d.Shapes = append(d.Shapes, Shape{Role: RoleFrame, Dash: true, Path: []Point{{l, e.y}, {r, e.y}}})
		if e.text != "" {
			_, h := m(e.text, false)
			d.Labels = append(d.Labels, Label{Text: "[" + e.text + "]", X: (l + r) / 2, Y: e.y + h/2 + 3, Role: RoleFrame})
		}
	}
	return span{l, r}
}

func textOnly(m Measure, t string) float32 {
	if t == "" {
		return 0
	}
	w, _, _ := measureLines(m, t, false)
	return w
}

// drawPart draws a participant's box, or an actor's stick figure, from top.
func (s *sequence) drawPart(d *Diagram, under *[]Shape, m Measure, p *participant, top float32) {
	if !p.actor {
		*under = append(*under, roundRect(p.x-p.w/2, top, p.w, p.h, 3, RoleNode))
		d.text(m, p.label, p.x, top+p.h/2, RoleNode, false)
		return
	}
	x, hy := p.x, top+8
	head := ellipse(x, hy, 7, 7)
	head.Role = RoleEdge
	figure := []Shape{
		{Role: RoleEdge, Path: []Point{{x, hy + 7}, {x, hy + 24}}},
		{Role: RoleEdge, Path: []Point{{x - 12, hy + 13}, {x + 12, hy + 13}}},
		{Role: RoleEdge, Path: []Point{{x - 10, hy + 36}, {x, hy + 24}, {x + 10, hy + 36}}},
		head,
	}
	*under = append(*under, figure...)
	d.text(m, p.label, x, top+seqActor+(p.h-seqActor)/2, RoleNode, false)
}

// seqHead draws a message's head at tip, the message going the way of
// dir (1 right, -1 left).
func seqHead(h headKind, tip Point, dir float32) []Shape {
	switch h {
	case headArrow:
		return []Shape{{Role: RoleEdge, Closed: true, Solid: true, Path: []Point{tip, {tip.X - dir*9, tip.Y - 4.5}, {tip.X - dir*9, tip.Y + 4.5}}}}
	case headOpen:
		return []Shape{{Role: RoleEdge, Path: []Point{{tip.X - dir*8, tip.Y - 5}, tip, {tip.X - dir*8, tip.Y + 5}}}}
	case headCross:
		return cross(Point{tip.X + dir*5, tip.Y}, Point{tip.X - dir*10, tip.Y})
	}
	return nil
}

// fit moves the diagram's shapes and labels so that they start at the
// top left corner, and sizes it to them.
func (d *Diagram) fit(m Measure, height float32) {
	minX, maxX := float32(0), float32(0)
	first := true
	see := func(x float32) {
		if first {
			minX, maxX, first = x, x, false
			return
		}
		minX, maxX = min(minX, x), max(maxX, x)
	}
	for _, sh := range d.Shapes {
		for _, p := range sh.Path {
			see(p.X)
		}
	}
	for _, l := range d.Labels {
		w, _ := m(l.Text, l.Bold)
		if l.Left {
			see(l.X)
			see(l.X + w)
		} else {
			see(l.X - w/2)
			see(l.X + w/2)
		}
	}
	minX -= 2
	for i := range d.Shapes {
		for j := range d.Shapes[i].Path {
			d.Shapes[i].Path[j].X -= minX
		}
	}
	for i := range d.Labels {
		d.Labels[i].X -= minX
	}
	d.Width, d.Height = maxX-minX+2, height
}
