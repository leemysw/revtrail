// INPUT: resources/icon.svg 应用图标。
// OUTPUT: AppIcon：欢迎窗口等界面用到的应用图标 SVG。
// POS: 内置应用图标的唯一入口（并入 glyph 图标包）。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package glyph

import (
	_ "embed"

	"github.com/egoist/mygo/ui"
)

//go:embed resources/icon.svg
var appIconSVG []byte

// AppIcon is the app's icon, drawn in the welcome window.
var AppIcon = ui.MustParseSVG(appIconSVG)
