// INPUT: Markdown 预览里 ```mermaid / ```dot / ```graphviz 代码块的源码与主题颜色。
// OUTPUT: DiagramBlock：把代码块画成图（随宽度缩放、随明暗主题配色，写到一半或画不出时显示源码与原因）。
// POS: Markdown 预览的图形渲染层：排版在 internal/diagram，这里只负责测量文字、缓存与绘制。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package mdview

import (
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"revtrail/internal/diagram"
	"revtrail/internal/theme"
	"revtrail/locales"
)

const (
	diagramFontSize   = 13
	diagramPad        = 8
	diagramCacheLimit = 64
)

type diagramKey struct{ lang, src string }

type diagramResult struct {
	d   *diagram.Diagram
	err error
}

// diagrams caches laid out diagrams, on the UI thread only.
var diagrams = map[diagramKey]diagramResult{}

func diagramStyle(bold, italic bool, size float32) style.Attr {
	if size <= 0 {
		size = diagramFontSize
	}
	attrs := []style.Attr{style.FontSize(size)}
	if bold {
		attrs = append(attrs, style.FontWeight(style.Bold))
	}
	if italic {
		attrs = append(attrs, style.Italic(true))
	}
	return style.Of(attrs...)
}

func measureDiagramText(text string, bold bool) (float32, float32) {
	l := ui.ShapeText(text, diagramStyle(bold, false, 0), 0)
	return l.Width, l.Height
}

func layoutDiagram(lang, src string) (*diagram.Diagram, error) {
	k := diagramKey{lang, src}
	if r, ok := diagrams[k]; ok {
		return r.d, r.err
	}
	d, err := diagram.Layout(lang, src, measureDiagramText)
	if len(diagrams) >= diagramCacheLimit {
		clear(diagrams)
	}
	diagrams[k] = diagramResult{d, err}
	return d, err
}

// DiagramBlock shows a Mermaid or DOT code block as its diagram, again as
// it is edited; while its fence is open, or where the diagram cannot be
// drawn, it shows the code, with the reason below.
func DiagramBlock(b *markdown.CodeBlockView) {
	ui.Dynamic(func() {
		src, open := b.Code(), b.Open()
		if open {
			markdown.DefaultCodeBlock(b)
			return
		}
		d, err := layoutDiagram(b.Language, src)
		if err != nil {
			ui.Column().Style(style.Width(style.Fill), style.Gap(4)).Children(func() {
				markdown.DefaultCodeBlock(b)
				ui.Text(locales.MdDiagramError(err.Error())).Style(style.FontSize(12), style.TextColor(theme.Of().Muted))
			})
			return
		}
		showDiagram(d)
	})
}

// showDiagram draws d centered, shrunk to the preview's width where it is
// wider, as Mermaid's useMaxWidth.
func showDiagram(d *diagram.Diagram) {
	w, h := d.Width+2*diagramPad, d.Height+2*diagramPad
	ui.Row().Style(style.Width(style.Fill), style.Justify(style.Center), style.Padding(4, 0)).Children(func() {
		ui.Box().Style(style.Width(style.Fill), style.MaxWidth(w), style.AspectRatio(w/h)).Draw(func(p *ui.Painter, r ui.Rect) {
			k := r.W / w
			p.Transform(ui.Matrix{A: k, D: k, X: r.X + diagramPad*k, Y: r.Y + diagramPad*k}, func() {
				paintDiagram(p, d)
			})
		})
	})
}

// paintDiagram paints d's shapes, then its labels, from (0, 0).
func paintDiagram(p *ui.Painter, d *diagram.Diagram) {
	pal := theme.Of()
	for _, sh := range d.Shapes {
		if len(sh.Path) < 2 {
			continue
		}
		var path ui.Path
		path.MoveTo(sh.Path[0].X, sh.Path[0].Y)
		if sh.Curve {
			for i := 1; i+2 < len(sh.Path); i += 3 {
				a, b, c := sh.Path[i], sh.Path[i+1], sh.Path[i+2]
				path.CubeTo(a.X, a.Y, b.X, b.Y, c.X, c.Y)
			}
		} else {
			for _, pt := range sh.Path[1:] {
				path.LineTo(pt.X, pt.Y)
			}
		}
		if sh.Closed {
			path.Close()
		}
		fill, stroke, width := pal.DiagramNode, pal.DiagramNodeEdge, float32(1)
		switch sh.Role {
		case diagram.RoleCluster:
			fill, stroke = pal.DiagramCluster, pal.DiagramClusterEdge
		case diagram.RoleNote:
			fill, stroke = pal.DiagramNote, pal.DiagramNoteEdge
		case diagram.RoleEdge:
			fill, stroke, width = pal.Editor, pal.DiagramLine, 1.5
			if sh.Solid {
				fill = pal.DiagramLine
			}
		case diagram.RoleFrame:
			stroke, sh.Closed = pal.DiagramNodeEdge, false
		case diagram.RoleActivation:
			fill = pal.DiagramCluster
		}
		if sh.Bold {
			width = 3
		}
		if sh.Closed {
			p.FillPath(&path, fill)
		}
		if sh.Dash {
			path.Dash(0, 4, 3)
		}
		p.StrokePath(&path, width, stroke)
	}
	for _, l := range d.Labels {
		color := pal.Text
		if l.Role == diagram.RoleNote {
			color = pal.DiagramNoteText
		}
		t := p.ShapeText(l.Text, diagramStyle(l.Bold, l.Italic, l.Size), 0)
		x, y := l.X-t.Width/2, l.Y-t.Height/2
		if l.Left {
			x = l.X
		}
		if l.Box {
			p.Fill(ui.Rect{X: x - 3, Y: y - 1, W: t.Width + 6, H: t.Height + 2}, pal.DiagramLabel, 2)
		}
		p.Text(t, x, y, color)
	}
}
