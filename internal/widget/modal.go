// INPUT: 对话框标题、尺寸、关闭 / 确认回调与内容构建函数。
// OUTPUT: Modal、ModalHeader、ModalHint：可复用的半透明遮罩模态框壳。
// POS: 不依赖 App 状态的通用对话框控件。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package widget

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/theme"
)

// Modal draws a dialog over a dimmed window backdrop: width and height are the
// maximum dimensions it takes (0 height fits its content). Escape calls
// dismiss, and Return calls enter when non-nil. It shows while the
// component calling it lasts: make it in a ui.Show.
func Modal(label string, width, height float32, dismiss, enter func(), body func()) {
	size := ui.Current().Size()
	pal := theme.Of()
	ui.Overlay(func() {
		back := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center), s.Background(theme.Shade(.14))).Modal()
		back.OverlayShortcut(0, ui.KeyEscape, dismiss)
		if enter != nil {
			back.OverlayShortcut(0, ui.KeyEnter, enter)
		}
		back.Children(func() {
			panel := ui.Column().Style(
				s.Width(func() s.Length { return s.Px(min(width, size.Get().Width-32)) }),
				s.Padding(18), s.Gap(12), s.Radius(9), s.BorderWidth(1), s.BorderColor(pal.PopoverEdge), s.Background(pal.Popover),
				s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 26, Spread: 0, Color: theme.Shade(.30)})).
				Role(ui.RoleAlertDialog).Label(label)
			if height > 0 {
				panel.Style(s.Height(func() s.Length { return s.Px(min(height, size.Get().Height-48)) }))
			}
			panel.Children(body)
		})
	})
}

// ModalHeader renders a dialog's title line with detail text and a close button.
func ModalHeader(title, detail, closeLabel string, dismiss func()) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
		ui.Text(title).Style(s.FontSize(FontSize(15)), s.FontWeight(s.Bold), s.SingleLine(true), s.NoShrink(true))
		ui.Text(detail).Style(s.FontSize(FontSize(11)), s.TextColor(theme.Of().Muted), s.SingleLine(true), s.Grow(1), s.Shrink(1))
		ui.Button(closeLabel).OnClick(dismiss)
	})
}

// ModalHint fills a dialog's body with one centered muted message.
func ModalHint(msg string) {
	ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(msg).Style(s.TextColor(theme.Of().Muted))
	})
}
