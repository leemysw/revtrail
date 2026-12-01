// INPUT: 对话框标题、尺寸、关闭 / 确认回调与内容构建函数。
// OUTPUT: Modal、ModalHeader、ModalHint：可复用的半透明遮罩模态框壳。
// POS: 不依赖 App 状态的通用对话框控件。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package widget

import (
	"github.com/egoist/mygo/ui"

	"revtrail/internal/theme"
)

// Modal draws a dialog over a dimmed window backdrop: width and height are the
// maximum dimensions it takes (0 height fits its content). Escape calls
// dismiss, and Return calls enter when non-nil.
func Modal(c *ui.Context, label string, width, height float32, dismiss, enter func(), body func()) {
	pal := theme.Of(c)
	w, h := c.Size()
	ui.Overlay(c, func() {
		back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).Center().Modal().Background(theme.Shade(.14))
		if back.OverlayShortcut(0, ui.KeyEscape) {
			dismiss()
		}
		if enter != nil && back.OverlayShortcut(0, ui.KeyEnter) {
			enter()
		}
		back.Children(func() {
			panel := ui.Column(c).Width(min(width, w-32)).Padding(18).Gap(12).
				Radius(9).Border(1, pal.PopoverEdge).Background(pal.Popover).Shadow(0, 8, 26, 0, theme.Shade(.30)).
				Role(ui.RoleAlertDialog).Label(label)
			if height > 0 {
				panel.Height(min(height, h-48))
			}
			panel.Children(body)
		})
	})
}

// ModalHeader renders a dialog's title line with detail text and a close button.
func ModalHeader(c *ui.Context, title, detail, closeLabel string, dismiss func()) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
		ui.Text(c, title).FontSize(FontSize(c, 15)).Bold().SingleLine().Shrink(0)
		ui.Text(c, detail).FontSize(FontSize(c, 11)).TextColor(theme.Of(c).Muted).SingleLine().Grow(1).Shrink(1)
		ui.Button(c, closeLabel).OnClick(dismiss)
	})
}

// ModalHint fills a dialog's body with one centered muted message.
func ModalHint(c *ui.Context, msg string) {
	ui.Box(c).Grow(1).Center().Children(func() { ui.Text(c, msg).TextColor(theme.Of(c).Muted) })
}
