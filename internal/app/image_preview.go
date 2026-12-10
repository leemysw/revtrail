// INPUT: 图片文件与平台剪贴板。
// OUTPUT: 图片预览与复制图片；SVG 文件按其文本画出的预览（svgPreview）。
// POS: 图片标签页与 SVG 预览的查看器。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

func isImagePath(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".bmp":
		return true
	}
	return false
}

const maxImagePixels = 64_000_000

func readCheckedImageBytes(path, verb string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, workspace.MaxSize+1))
	if err != nil {
		return nil, err
	}
	if len(data) > workspace.MaxSize {
		return nil, fmt.Errorf("image is too large to %s", verb)
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("cannot decode image: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return nil, fmt.Errorf("image dimensions are too large to %s", verb)
	}
	return data, nil
}

func readImage(path string) (*ui.Bitmap, error) {
	data, err := readCheckedImageBytes(path, "preview")
	if err != nil {
		return nil, err
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil, fmt.Errorf("cannot decode image: %w", err)
	}
	return bitmap, nil
}

func (a *App) imagePreview(g *group, d *doc) {
	w, h := d.image.Size()
	preview := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(20), s.Gap(10), s.Align(s.Center)).
		Focusable().FocusRing(false).Label(locales.MsgImagePreviewArea()).OnShortcut(ui.Cmd, ui.KeyC, func() { a.copyPreviewImage(d.path) })
	takeFocus := func() {
		if a.focusImage == d.path && a.focus == g {
			preview.Focus()
			a.focusImage = ""
		}
	}
	a.sync(takeFocus)
	preview.Children(func() {
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Image(d.image).Fit(ui.ScaleDown).Style(s.Width(s.Fill), s.Height(s.Fill)).Label(locales.MsgImagePreview())
		})
		ui.Textf("%d × %d · %s", w, h, widget.ByteSize(d.size)).Style(s.FontSize(widget.FontSize(11)), s.TextColor(theme.Of().Muted), s.SingleLine(true))
	})
}

func (a *App) copyPreviewImage(path string) {
	go func() {
		bitmap, err := imagePNG(path)
		a.post.Post(func() {
			if err == nil {
				err = a.host.CopyImage(bitmap)
			}
			if err != nil {
				a.note(locales.MsgCouldNotCopyImage()+describeErr(err), true)
			}
		})
	}()
}

func imagePNG(path string) ([]byte, error) {
	data, err := readCheckedImageBytes(path, "copy")
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func (a *App) syncPreviewFocus(g *group, path string, el ui.Element, focus func()) {
	a.sync(func() {
		if a.focusGroupTarget == g && g.markdownModes[path] == markdownRendered && !el.FocusWithin() {
			focus()
		}
	})
	a.followFocus(g, el)
}

// svgPreview draws an SVG file's text as an image, as IntelliJ's preview,
// following the edits; text that does not parse says so.
func (a *App) svgPreview(g *group, d *doc) {
	pane := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Padding(20), s.Gap(10), s.Align(s.Center)).
		Focusable().FocusRing(false).Label(locales.MsgImagePreviewArea())
	a.syncPreviewFocus(g, d.path, pane, func() { pane.Focus() })
	pane.Children(func() {
		ui.DynamicOn(func() uint64 { a.track(); return d.buf.Version() }, func(v uint64) {
			if !d.svgCached || v != d.svgVersion {
				d.svg, d.svgErr = ui.ParseSVG([]byte(d.buf.String()))
				d.svgVersion, d.svgCached = v, true
			}
			ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				if d.svgErr != nil || d.svg == nil {
					ui.Text(locales.MsgSvgInvalid()).Style(s.TextColor(theme.Of().Muted))
					return
				}
				ui.Image(d.svg).Fit(ui.ScaleDown).Style(s.Width(s.Fill), s.Height(s.Fill)).Label(locales.MsgImagePreview())
			})
			if d.svgErr == nil && d.svg != nil {
				w, h := d.svg.Size()
				ui.Textf("%g × %g", w, h).Style(s.FontSize(widget.FontSize(11)), s.TextColor(theme.Of().Muted), s.SingleLine(true))
			}
		})
	})
}
