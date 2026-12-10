// INPUT: mygo/ui、theme 调色板。
// OUTPUT: FontSize、KeyLabel / ShortcutLabel、HighlightText(Style)、ShortErr、ByteSize：文字尺寸、快捷键写法、匹配高亮与短文本格式。
// POS: 界面文字的通用小工具。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package widget

import (
	"fmt"
	"runtime"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/theme"
)

// FontSize scales a label relative to the standard 13 pt interface.
func FontSize(size float32) float32 { return ui.Untrack(ui.Current().Theme).Rem(size / 13) }

// KeyLabel shows a shortcut as the platform writes it: ⇧⌘O on macOS,
// Ctrl+Shift+O elsewhere.
func KeyLabel(mods, key string) string {
	if runtime.GOOS == "darwin" {
		return strings.NewReplacer("Shift+", "⇧", "Ctrl+", "⌃", "Alt+", "⌥", "Cmd+", "⌘").Replace(mods) + key
	}
	return strings.ReplaceAll(mods, "Cmd+", "Ctrl+") + key
}

// ShortcutLabel shows Cmd+key as the platform writes it.
func ShortcutLabel(key string) string { return KeyLabel("Cmd+", key) }

// HighlightText shows name with the characters the query matched bold,
// hits being byte offsets of the whole path and name starting at off.
// selected may be a function of the state, which the text follows.
func HighlightText[B style.BoolValue](name string, hits []int, off int, selected B) {
	pal := theme.Of()
	HighlightTextStyle(name, hits, off, 13, pal.Text).Style(style.When(selected, style.TextColor(theme.OnAccent)))
}

// HighlightTextStyle is HighlightText in a size and color of its own.
func HighlightTextStyle[C style.ColorValue](name string, hits []int, off int, fontSize float32, color C) ui.Element {
	return ui.Row().Style(style.Align(style.Stretch), style.TextColor(color)).Children(func() {
		run, bold := "", false
		flush := func() {
			if run == "" {
				return
			}
			t := ui.Text(run).Style(style.FontSize(fontSize), style.SingleLine(true))
			if bold {
				t.Style(style.FontWeight(style.Bold), style.Underline(true))
			}
			run = ""
		}
		for i, r := range name {
			hit := slices.Contains(hits, off+i)
			if hit != bold {
				flush()
				bold = hit
			}
			run += string(r)
		}
		flush()
	})
}

func ShortErr(err error) string {
	s := err.Error()
	if r := []rune(s); len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return s
}

func ByteSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}
