// INPUT: mygo/ui、theme 调色板、glyph 图标。
// OUTPUT: GlyphButton / IconButton / IconButtonWithState：标题旁与工具栏的无边框图标按钮；开启状态是 IntelliJ 的灰底。
// POS: 界面图标按钮的唯一实现。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package widget

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/theme"
)

// GlyphButton is an icon button of a heading: smaller than the toolbar's,
// as the actions beside a source list's title. on and disabled may be
// functions of the state, which the button follows.
func GlyphButton[O, D s.BoolValue](icon *ui.SVG, label, tip string, on O, disabled D) ui.Element {
	return iconButton(icon, label, tip, on, disabled, 3, 4, 13)
}

// IconButton is a borderless toolbar button showing an icon, as AppKit's.
func IconButton[O s.BoolValue](icon *ui.SVG, label, tip string, on O) ui.Element {
	return iconButton(icon, label, tip, on, false, 6, 6, 16)
}

// IconButtonWithState is IconButton that may be disabled, with corners of
// radius.
func IconButtonWithState[O, D s.BoolValue](icon *ui.SVG, label, tip string, on O, disabled D, radius float32) ui.Element {
	return iconButton(icon, label, tip, on, disabled, 6, radius, 16)
}

// iconButton is IntelliJ's action button: a gray box behind the icon
// while hovered, pressed, or on (a toggled action), and none while
// disabled.
func iconButton[O, D s.BoolValue](icon *ui.SVG, label, tip string, on O, disabled D, pad, radius, size float32) ui.Element {
	pal := theme.Of()
	b := ui.ButtonBase().Label(label).Tooltip(tip).KeepFocus().Disabled(disabled).Style(
		s.Padding(pad), s.Radius(radius), s.NoShrink(true), s.TextColor(pal.Muted),
		s.Hover(s.Background(pal.Pill)), s.Pressed(s.Background(pal.Pill)),
		s.Disabled(s.Background(s.Transparent)),
		s.When(on, s.Background(pal.ListSelectionInactive), s.TextColor(pal.Text),
			s.Hover(s.Background(pal.ListSelectionInactive)), s.Pressed(s.Background(pal.ListSelectionInactive))),
	)
	b.Children(func() { ui.Icon(icon).Style(s.Width(size), s.Height(size), s.NoShrink(true)) })
	return b
}
