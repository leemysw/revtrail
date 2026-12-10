// INPUT: 代码块语言（mermaid / dot / graphviz）、图的源码与文字测量函数。
// OUTPUT: Layout 排好的 Diagram（形状、折线与贝塞尔曲线、文字的位置与角色），不支持的图返回 ErrUnsupported。
// POS: Markdown 预览图形渲染的入口：按 Mermaid 图的种类分派，DOT 与流程、状态、类图经 graphviz 排版。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package diagram

import (
	"errors"
	"strings"
)

// Point is a point of a diagram, in DIPs from its top left corner.
type Point struct{ X, Y float32 }

// Role says what a shape or a label is part of, which picks its colors.
type Role uint8

const (
	// RoleNode is a node, a participant or a state.
	RoleNode Role = iota
	// RoleCluster is a subgraph, a namespace or a composite state.
	RoleCluster
	// RoleNote is a note.
	RoleNote
	// RoleEdge is an edge, a message or an arrowhead.
	RoleEdge
	// RoleFrame is a sequence diagram's loop, alt or opt frame.
	RoleFrame
	// RoleActivation is a participant's activation bar.
	RoleActivation
)

// Shape is a path to paint: lines through Path, or, when Curve, cubic
// Bézier curves from Path[0], their control points and ends by threes.
type Shape struct {
	Role   Role
	Path   []Point
	Curve  bool
	Closed bool // filled in its role's color, or the line's when Solid
	Solid  bool // filled in the line color: arrowheads, start states, fork bars
	Dash   bool
	Bold   bool
}

// Label is one line of text, centered on (X, Y), or starting at X when
// Left.
type Label struct {
	Text   string
	X, Y   float32
	Left   bool
	Role   Role
	Bold   bool
	Italic bool
	Size   float32 // font size, 0 for the diagram's own
	Box    bool    // on a background of its own, as an edge's label
}

// Diagram is a diagram laid out: what to paint in a Width × Height box.
type Diagram struct {
	Width, Height float32
	Shapes        []Shape
	Labels        []Label
}

// Measure gives the width and height of a line of text in the diagram's
// font, bold or not.
type Measure func(text string, bold bool) (w, h float32)

// ErrUnsupported is the error for Mermaid diagrams of kinds not drawn.
var ErrUnsupported = errors.New("unsupported diagram type")

// Layout lays out the diagram src of a code block in lang, measuring its
// texts with m.
func Layout(lang, src string, m Measure) (d *Diagram, err error) {
	switch strings.ToLower(lang) {
	case "dot", "graphviz":
		return layoutDOT(src)
	case "mermaid":
	default:
		return nil, ErrUnsupported
	}
	lines := mermaidLines(src)
	if len(lines) == 0 {
		return nil, errors.New("empty diagram")
	}
	head := strings.Fields(lines[0])[0]
	body := lines[1:]
	switch strings.ToLower(head) {
	case "flowchart", "graph":
		dir := "TB"
		if f := strings.Fields(lines[0]); len(f) > 1 {
			dir = f[1]
		}
		g, err := parseFlowchart(dir, body)
		if err != nil {
			return nil, err
		}
		return g.layout(m)
	case "statediagram", "statediagram-v2":
		g, err := parseState(body)
		if err != nil {
			return nil, err
		}
		return g.layout(m)
	case "classdiagram", "classdiagram-v2":
		g, err := parseClass(body)
		if err != nil {
			return nil, err
		}
		return g.layout(m)
	case "sequencediagram":
		sq, err := parseSequence(body)
		if err != nil {
			return nil, err
		}
		return sq.layout(m), nil
	}
	return nil, ErrUnsupported
}

// mermaidLines is src's statements: lines without comments, directives,
// front matter and blank ones, trimmed.
func mermaidLines(src string) []string {
	var out []string
	raw := strings.Split(strings.ReplaceAll(src, "\r\n", "\n"), "\n")
	i := 0
	for i < len(raw) && strings.TrimSpace(raw[i]) == "" {
		i++
	}
	if i < len(raw) && strings.TrimSpace(raw[i]) == "---" {
		for i++; i < len(raw) && strings.TrimSpace(raw[i]) != "---"; i++ {
		}
		i++
	}
	for ; i < len(raw); i++ {
		l := strings.TrimSpace(raw[i])
		if strings.HasPrefix(l, "%%") || l == "" {
			continue
		}
		out = append(out, l)
	}
	return out
}
