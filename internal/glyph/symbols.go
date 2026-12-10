// INPUT: svgs.go 的图标。
// OUTPUT: Draw：在指定大小的方框里按指定颜色画图标。
// POS: 界面画图标的唯一入口。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package glyph

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Draw draws icon in a square box of size, tinted with color. Either may
// be a function of the state, which the icon then follows.
func Draw[I ui.SVGValue, C s.ColorValue](icon I, size float32, color C) ui.Element {
	return ui.Icon(icon).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.TextColor(color))
}
