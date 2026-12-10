// INPUT: TeX / Typst 数学公式源码、字号、文字颜色与系统 OpenType MATH 字体。
// OUTPUT: 纯 Go 数学公式排版与绘制（行内 InlineObject 与块级 display 视图），支持 $...$、$$...$$ 与 ```math / ```typst 代码块。
// POS: Markdown 预览的数学公式渲染层（依赖 Apache-2.0 的 untie，缺字体时回退到源码显示）。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package mdview

import (
	"context"
	"math"
	"os"
	"runtime"
	"strings"
	"sync"

	"github.com/caelyreth/untie"
	"github.com/caelyreth/untie/display"
	"github.com/caelyreth/untie/geometry"
	"github.com/caelyreth/untie/render"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"

	"revtrail/internal/theme"
)

const (
	mathCacheLimit  = 512
	mathDisplaySize = float32(17)
	mathBlockPadX   = float32(8)
	mathBlockPadY   = float32(6)
	mathInlinePadX  = float32(1)
	mathInlinePadY  = float32(1)
)

type mathCacheKey struct {
	dialect  untie.Dialect
	mode     untie.Mode
	sizeBits uint32
	source   string
}

type mathCacheEntry struct {
	box *display.Box
	ok  bool
}

var (
	mathRendererOnce sync.Once
	mathRendererInst *untie.Renderer

	mathCacheMu sync.Mutex
	mathCache   = map[mathCacheKey]mathCacheEntry{}
)

// mathFontCandidates lists standard OpenType MATH fonts across operating
// systems. REVTRAIL_MATH_FONT overrides the search order when set.
func mathFontCandidates() []string {
	var paths []string
	if env := strings.TrimSpace(os.Getenv("REVTRAIL_MATH_FONT")); env != "" {
		paths = append(paths, env)
	}
	switch runtime.GOOS {
	case "darwin":
		paths = append(paths,
			"/System/Library/Fonts/Supplemental/STIXTwoMath.otf",
			"/Library/Fonts/NewCMMath-Book.otf",
			"/Library/Fonts/STIXTwoMath-Regular.otf",
			"/Library/Fonts/LatinModernMath-Regular.otf",
		)
	case "windows":
		winDir := os.Getenv("WINDIR")
		if winDir == "" {
			winDir = `C:\Windows`
		}
		paths = append(paths,
			winDir+`\Fonts\cambria.ttc`,
			winDir+`\Fonts\STIXTwoMath-Regular.otf`,
		)
	default:
		paths = append(paths,
			"/usr/share/fonts/opentype/stix/STIXTwoMath-Regular.otf",
			"/usr/share/fonts/truetype/stix/STIXTwoMath-Regular.otf",
			"/usr/share/fonts/OTF/STIXTwoMath-Regular.otf",
			"/usr/share/fonts/opentype/newcomputermodern/NewCMMath-Book.otf",
			"/usr/share/fonts/OTF/NewCMMath-Book.otf",
			"/usr/share/fonts/opentype/lm-math/latinmodern-math.otf",
			"/usr/share/fonts/OTF/latinmodern-math.otf",
			"/usr/share/fonts/truetype/dejavu/DejaVuMathTeXGyre.ttf",
			"/usr/share/fonts/opentype/libertinus/LibertinusMath-Regular.otf",
		)
	}
	return paths
}

func loadMathRenderer() *untie.Renderer {
	mathRendererOnce.Do(func() {
		for _, path := range mathFontCandidates() {
			data, err := os.ReadFile(path)
			if err != nil {
				continue
			}
			fonts, err := untie.LoadMathFont(data)
			if err != nil {
				continue
			}
			r, err := untie.NewRenderer(fonts, untie.RendererOptions{
				CacheEntries: 256,
			})
			if err == nil {
				mathRendererInst = r
				return
			}
		}
	})
	return mathRendererInst
}

// HasMathRenderer reports whether an OpenType MATH font was loaded on this host.
func HasMathRenderer() bool { return loadMathRenderer() != nil }

// LayoutMathBox lays out a TeX or Typst math expression with bounded caching.
func LayoutMathBox(source string, dialect untie.Dialect, mode untie.Mode, size float32) (*display.Box, bool) {
	source = strings.TrimSpace(source)
	if source == "" || size <= 0 {
		return nil, false
	}
	r := loadMathRenderer()
	if r == nil {
		return nil, false
	}
	key := mathCacheKey{
		dialect:  dialect,
		mode:     mode,
		sizeBits: math.Float32bits(size),
		source:   source,
	}
	mathCacheMu.Lock()
	if e, ok := mathCache[key]; ok {
		mathCacheMu.Unlock()
		return e.box, e.ok
	}
	mathCacheMu.Unlock()

	res, err := r.Render(context.Background(), source, untie.RenderRequest{
		Dialect: dialect,
		Mode:    mode,
		Style:   display.Style{Size: size},
	})
	ok := err == nil && res.Box != nil && res.Box.Width > 0
	var box *display.Box
	if ok {
		box = res.Box
	}

	mathCacheMu.Lock()
	if len(mathCache) >= mathCacheLimit {
		clear(mathCache)
	}
	mathCache[key] = mathCacheEntry{box: box, ok: ok}
	mathCacheMu.Unlock()
	return box, ok
}

func paintMathBox(p *ui.Painter, box *display.Box, ox, oy float32, color s.Color) {
	_ = render.Walk(box, func(cmd render.Command) error {
		switch cmd.Kind {
		case render.CommandRule:
			p.Fill(ui.Rect{
				X: ox + cmd.Rect.X,
				Y: oy + cmd.Rect.Y,
				W: cmd.Rect.Width,
				H: cmd.Rect.Height,
			}, color, 0)
		case render.CommandPath:
			var path ui.Path
			for _, seg := range cmd.Path.Segments {
				switch seg.Op {
				case geometry.SegMoveTo:
					pt := seg.Points[0]
					path.MoveTo(ox+cmd.At.X+pt.X*cmd.Em, oy+cmd.At.Y+pt.Y*cmd.Em)
				case geometry.SegLineTo:
					pt := seg.Points[0]
					path.LineTo(ox+cmd.At.X+pt.X*cmd.Em, oy+cmd.At.Y+pt.Y*cmd.Em)
				case geometry.SegQuadTo:
					c0, pt := seg.Points[0], seg.Points[1]
					path.QuadTo(
						ox+cmd.At.X+c0.X*cmd.Em, oy+cmd.At.Y+c0.Y*cmd.Em,
						ox+cmd.At.X+pt.X*cmd.Em, oy+cmd.At.Y+pt.Y*cmd.Em,
					)
				case geometry.SegCubeTo:
					c0, c1, pt := seg.Points[0], seg.Points[1], seg.Points[2]
					path.CubeTo(
						ox+cmd.At.X+c0.X*cmd.Em, oy+cmd.At.Y+c0.Y*cmd.Em,
						ox+cmd.At.X+c1.X*cmd.Em, oy+cmd.At.Y+c1.Y*cmd.Em,
						ox+cmd.At.X+pt.X*cmd.Em, oy+cmd.At.Y+pt.Y*cmd.Em,
					)
				case geometry.SegClose:
					path.Close()
				}
			}
			p.FillPath(&path, color)
		}
		return nil
	})
}

// InlineMath lays out inline TeX math as a baseline-aligned mygo InlineObject.
func InlineMath(tex string, size float32, color func() s.Color) (markdown.InlineObject, bool) {
	box, ok := LayoutMathBox(tex, untie.TeX, untie.Inline, size)
	if !ok {
		return markdown.InlineObject{}, false
	}
	ov := max(float32(0), box.Overflow)
	padX := mathInlinePadX + ov
	padY := mathInlinePadY + ov
	ascent := box.Ascent + padY
	descent := box.Descent + padY
	return markdown.InlineObject{
		Width:  box.Width + 2*padX,
		Height: ascent,
		Depth:  descent,
		Draw: func(p *ui.Painter, r ui.Rect) {
			paintMathBox(p, box, r.X+padX, r.Y+ascent, color())
		},
	}, true
}

// DisplayMath renders a centered, horizontally scrollable display math block.
func DisplayMath(source string, dialect untie.Dialect) {
	pal := theme.Of()
	box, ok := LayoutMathBox(source, dialect, untie.Display, mathDisplaySize)
	if !ok {
		ui.Box().Style(s.Width(s.Fill), s.Padding(8, 12), s.Radius(6), s.Background(pal.CodeBlock)).Children(func() {
			ui.Text(strings.TrimSpace(source)).Style(s.FontSize(13), s.TextColor(pal.Muted))
		})
		return
	}
	ov := max(float32(0), box.Overflow)
	padX := mathBlockPadX + ov
	padY := mathBlockPadY + ov
	w := box.Width + 2*padX
	h := box.Ascent + box.Descent + 2*padY
	textColor := pal.Text
	ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Justify(s.Center), s.Padding(4, 0)).Children(func() {
			ui.Box().Style(s.Width(w), s.Height(h), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
				paintMathBox(p, box, r.X+padX, r.Y+padY+box.Ascent, textColor)
			})
		})
	})
}
