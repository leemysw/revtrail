// INPUT: DOT 源码（用户写的，或由 Mermaid 图生成）。
// OUTPUT: graphviz 排版结果（xdot JSON）的解析、坐标翻转与绘制指令到 Shape / Label 的换算；DOT 代码块的 Diagram。
// POS: 本包与 go-graphviz（纯 Go 的 wasm 版 graphviz）之间唯一的接口，串行调用。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package diagram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"

	"github.com/goccy/go-graphviz"
)

// gv is the one graphviz context, which is not safe for concurrent use.
var gv struct {
	sync.Mutex
	g *graphviz.Graphviz
}

// xdot is graphviz's JSON output: the graph's box and draw operations of
// its objects (clusters, then nodes) and edges.
type xdot struct {
	BB      string    `json:"bb"`
	Objects []xobject `json:"objects"`
	Edges   []xedge   `json:"edges"`
}

type xobject struct {
	Name   string `json:"name"`
	ID     string `json:"id"`
	Pos    string `json:"pos"`
	Width  string `json:"width"`
	Height string `json:"height"`
	BB     string `json:"bb"`
	LP     string `json:"lp"`
	Draw   []xop  `json:"_draw_"`
	LDraw  []xop  `json:"_ldraw_"`
}

type xedge struct {
	ID     string `json:"id"`
	LP     string `json:"lp"`
	HeadLP string `json:"head_lp"`
	TailLP string `json:"tail_lp"`
	Draw   []xop  `json:"_draw_"`
	HDraw  []xop  `json:"_hdraw_"`
	TDraw  []xop  `json:"_tdraw_"`
	LDraw  []xop  `json:"_ldraw_"`
	HLDraw []xop  `json:"_hldraw_"`
	TLDraw []xop  `json:"_tldraw_"`
}

type xop struct {
	Op     string       `json:"op"`
	Points [][2]float32 `json:"points"`
	Rect   []float32    `json:"rect"`
	Pt     []float32    `json:"pt"`
	Align  string       `json:"align"`
	Text   string       `json:"text"`
	Size   float32      `json:"size"`
	Style  string       `json:"style"`
	Face   string       `json:"face"`
}

// render lays dot out with graphviz.
func render(dot string) (res *xdot, err error) {
	gv.Lock()
	defer gv.Unlock()
	defer func() {
		if r := recover(); r != nil {
			res, err = nil, fmt.Errorf("graphviz: %v", r)
		}
	}()
	ctx := context.Background()
	if gv.g == nil {
		g, err := graphviz.New(ctx)
		if err != nil {
			return nil, err
		}
		gv.g = g
	}
	gr, err := graphviz.ParseBytes([]byte(dot))
	if err != nil {
		return nil, err
	}
	if gr == nil {
		return nil, errors.New("invalid DOT")
	}
	defer gr.Close()
	var buf bytes.Buffer
	if err := gv.g.Render(ctx, gr, graphviz.Format("json"), &buf); err != nil {
		return nil, err
	}
	res = &xdot{}
	if err := json.Unmarshal(buf.Bytes(), res); err != nil {
		return nil, err
	}
	return res, nil
}

// frame flips graphviz's coordinates, whose y grows upward, to the
// diagram's.
type frame struct{ h float32 }

func newFrame(bb string) (frame, float32, error) {
	v := floats(bb)
	if len(v) != 4 {
		return frame{}, 0, errors.New("graphviz: no bounding box")
	}
	return frame{h: v[3]}, v[2], nil
}

func (f frame) pt(x, y float32) Point { return Point{x, f.h - y} }

// at parses a "x,y" position.
func (f frame) at(s string) (Point, bool) {
	v := floats(s)
	if len(v) < 2 {
		return Point{}, false
	}
	return f.pt(v[0], v[1]), true
}

func floats(s string) []float32 {
	var out []float32
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' }) {
		v, err := strconv.ParseFloat(f, 32)
		if err != nil {
			return nil
		}
		out = append(out, float32(v))
	}
	return out
}

// shapes turns draw operations into shapes of role: polygons, polylines,
// Bézier curves and ellipses, filled when graphviz fills them or closed
// is set for outlines.
func (f frame) shapes(ops []xop, role Role, solid bool) []Shape {
	var out []Shape
	dash, bold := false, false
	for _, op := range ops {
		switch op.Op {
		case "S":
			dash = strings.HasPrefix(op.Style, "dashed") || strings.HasPrefix(op.Style, "dotted")
			bold = strings.HasPrefix(op.Style, "bold") || strings.HasPrefix(op.Style, "setlinewidth")
		case "P", "p", "L", "b", "B":
			sh := Shape{Role: role, Dash: dash, Bold: bold, Curve: op.Op == "b" || op.Op == "B", Closed: op.Op != "L" && op.Op != "b"}
			if op.Op == "b" && len(op.Points) > 1 && op.Points[0] == op.Points[len(op.Points)-1] {
				sh.Closed = true
			}
			if role == RoleEdge && sh.Closed {
				sh.Solid = solid || op.Op == "P" || op.Op == "B"
			}
			for _, p := range op.Points {
				sh.Path = append(sh.Path, f.pt(p[0], p[1]))
			}
			if len(sh.Path) > 1 {
				out = append(out, sh)
			}
		case "E", "e":
			if len(op.Rect) == 4 {
				c := f.pt(op.Rect[0], op.Rect[1])
				sh := ellipse(c.X, c.Y, op.Rect[2], op.Rect[3])
				sh.Role, sh.Dash = role, dash
				sh.Solid = role == RoleEdge && (solid || op.Op == "E")
				out = append(out, sh)
			}
		}
	}
	return out
}

// labels turns text operations into labels of role.
func (f frame) labels(ops []xop, role Role) []Label {
	var out []Label
	size := float32(14)
	bold, italic := false, false
	for _, op := range ops {
		switch op.Op {
		case "F":
			size = op.Size
			face := strings.ToLower(op.Face)
			bold, italic = strings.Contains(face, "bold"), strings.Contains(face, "italic") || strings.Contains(face, "oblique")
		case "T":
			if len(op.Pt) < 2 || strings.TrimSpace(op.Text) == "" {
				continue
			}
			p := f.pt(op.Pt[0], op.Pt[1])
			l := Label{Text: op.Text, X: p.X, Y: p.Y - size*0.3, Role: role, Size: size, Bold: bold, Italic: italic}
			switch op.Align {
			case "l":
				l.Left = true
			case "r":
				l.Left = true
				l.X -= textWidth(op, size)
			}
			out = append(out, l)
		}
	}
	return out
}

// textWidth is graphviz's estimate of a text's width, which a right
// aligned label starts that far before its point.
func textWidth(op xop, size float32) float32 {
	return float32(len([]rune(op.Text))) * size * 0.5
}

// ellipse is the closed curve of an ellipse of radii rx, ry around (cx,
// cy), in four Bézier arcs.
func ellipse(cx, cy, rx, ry float32) Shape {
	const k = 0.5522848
	kx, ky := rx*k, ry*k
	return Shape{Curve: true, Closed: true, Path: []Point{
		{cx + rx, cy},
		{cx + rx, cy + ky}, {cx + kx, cy + ry}, {cx, cy + ry},
		{cx - kx, cy + ry}, {cx - rx, cy + ky}, {cx - rx, cy},
		{cx - rx, cy - ky}, {cx - kx, cy - ry}, {cx, cy - ry},
		{cx + kx, cy - ry}, {cx + rx, cy - ky}, {cx + rx, cy},
	}}
}

// layoutDOT lays a DOT graph out as graphviz draws it, in the diagram's
// colors.
func layoutDOT(src string) (*Diagram, error) {
	res, err := render(src)
	if err != nil {
		return nil, err
	}
	f, w, err := newFrame(res.BB)
	if err != nil {
		return nil, err
	}
	d := &Diagram{Width: w, Height: f.h}
	var nodes []xobject
	for _, o := range res.Objects {
		if o.BB != "" {
			d.Shapes = append(d.Shapes, f.shapes(o.Draw, RoleCluster, false)...)
			d.Labels = append(d.Labels, f.labels(o.LDraw, RoleCluster)...)
		} else {
			nodes = append(nodes, o)
		}
	}
	for _, e := range res.Edges {
		d.Shapes = append(d.Shapes, f.shapes(e.Draw, RoleEdge, false)...)
		d.Shapes = append(d.Shapes, f.shapes(e.HDraw, RoleEdge, false)...)
		d.Shapes = append(d.Shapes, f.shapes(e.TDraw, RoleEdge, false)...)
	}
	for _, o := range nodes {
		d.Shapes = append(d.Shapes, f.shapes(o.Draw, RoleNode, false)...)
		d.Labels = append(d.Labels, f.labels(o.LDraw, RoleNode)...)
	}
	for _, e := range res.Edges {
		for _, ops := range [][]xop{e.LDraw, e.HLDraw, e.TLDraw} {
			d.Labels = append(d.Labels, f.labels(ops, RoleEdge)...)
		}
	}
	return d, nil
}

// dist is the distance between a and b.
func dist(a, b Point) float32 {
	return float32(math.Hypot(float64(a.X-b.X), float64(a.Y-b.Y)))
}
