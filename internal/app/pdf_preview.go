// INPUT: PDF 文件的文档、原生 PDF 引擎（internal/platform.OpenPDF + internal/pdfui）与回退网页视图（mygo.WebView）。
// OUTPUT: isPDFPath、readPDFMeta；pdfPreview：macOS 原生 PDF 阅读与荧光笔批注视图（其他平台回退 WebView 或降级界面）；closePDFViews / closePDFPreview 释放视图。
// POS: PDF 文件的阅读与批注预览器，与图片和十六进制视图并列。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/pdfui"
	"revtrail/internal/platform"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

func isPDFPath(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".pdf")
}

// supportsWebViewPDF reports whether the platform's embedded web view
// renders local PDF files natively when the native PDF engine is unavailable.
func supportsWebViewPDF() bool {
	return runtime.GOOS == "darwin" || runtime.GOOS == "windows"
}

const pdfHeaderScanBytes = 1024

// readPDFMeta checks whether path is a regular file carrying a PDF header
// without reading the whole file into memory or applying the text size cap.
func readPDFMeta(path string) (workspace.File, bool, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return workspace.File{}, false, err
	}
	if !fi.Mode().IsRegular() {
		return workspace.File{}, false, fmt.Errorf("%s: %w", filepath.Base(path), workspace.ErrNotRegular)
	}
	file, err := os.Open(path)
	if err != nil {
		return workspace.File{}, false, err
	}
	defer file.Close()
	head, err := io.ReadAll(io.LimitReader(file, pdfHeaderScanBytes))
	if err != nil {
		return workspace.File{}, false, err
	}
	if !bytes.Contains(head, []byte("%PDF-")) {
		return workspace.File{}, false, nil
	}
	return workspace.File{
		Kind:    workspace.Binary,
		Size:    fi.Size(),
		ModTime: fi.ModTime(),
	}, true, nil
}

// pdfView holds one group's PDF reader: either the native PDFKit-backed
// pdfui.State (with highlighter annotations and search) or a fallback
// mygo.WebView on platforms without a native PDF engine.
type pdfView struct {
	native *pdfui.State
	web    *mygo.WebView
	err    error
	loaded bool
	path   string
	stamp  fileStamp
	failed string
}

func (pv *pdfView) close() {
	if pv == nil {
		return
	}
	if pv.native != nil {
		pv.native.Close()
		pv.native = nil
	}
	if pv.web != nil {
		pv.web.Destroy()
		pv.web = nil
	}
}

func (a *App) closePDFViews() {
	for _, g := range a.groups() {
		for path, pv := range g.pdfViews {
			pv.close()
			delete(g.pdfViews, path)
		}
	}
}

func (a *App) closePDFPreview(path string) {
	for _, g := range a.groups() {
		if pv := g.pdfViews[path]; pv != nil {
			pv.close()
			delete(g.pdfViews, path)
		}
	}
}

func (a *App) ensurePDFView(g *group, d *doc) *pdfView {
	if g.pdfViews == nil {
		g.pdfViews = map[string]*pdfView{}
	}
	pv := g.pdfViews[d.path]
	if pv != nil {
		return pv
	}
	pv = &pdfView{}
	g.pdfViews[d.path] = pv

	// Prefer the native PDF engine (PDFKit on macOS) for rich reading & annotations.
	if nativeDoc, err := platform.OpenPDF(d.path); err == nil {
		if nativeDoc.PageCount() > 0 {
			pv.native = pdfui.NewState(d.path, nativeDoc)
			pv.loaded, pv.path, pv.stamp = true, d.path, d.stamp
			return pv
		}
		nativeDoc.Close()
	} else if !errors.Is(err, errors.ErrUnsupported) {
		pv.err = err
	}

	if !supportsWebViewPDF() {
		return pv
	}
	h, ok := a.host.(*windowHost)
	if !ok {
		return pv
	}
	pv.web, pv.err = h.win.NewWebView(mygo.WebViewOptions{
		Page: mygo.PageOptions{
			Untrusted:   true,
			PinchZoom:   true,
			ZoomControl: true,
		},
	})
	if pv.web == nil {
		return pv
	}
	page := pv.web.Page()
	page.OnWillNavigate(func(e *mygo.NavigateEvent) {
		if sameLocalFileURL(e.URL, d.path) {
			return
		}
		e.PreventDefault()
		if e.UserInitiated && isExternalPDFURL(e.URL) {
			a.services.OpenURL(e.URL)
		}
	})
	page.SetWindowOpenHandler(func(req mygo.WindowOpenRequest) *mygo.WindowOptions {
		if req.UserInitiated && isExternalPDFURL(req.URL) {
			a.services.OpenURL(req.URL)
		}
		return nil
	})
	page.OnDidFailLoad(func(err *mygo.LoadError) {
		if err == nil || err.Code == -999 || err.Code == 102 {
			return
		}
		desc := strings.TrimSpace(err.Description)
		if desc == "" {
			desc = locales.PdfLoadFailed()
		}
		a.post.Post(func() {
			if g.pdfViews[d.path] != pv || pv.web == nil {
				return
			}
			pv.failed = desc
		})
	})
	page.OnDidFinishLoad(func() {
		a.post.Post(func() {
			if g.pdfViews[d.path] != pv || pv.web == nil {
				return
			}
			pv.failed = ""
		})
	})
	page.OnRenderProcessGone(func(string) {
		a.post.Post(func() {
			if g.pdfViews[d.path] != pv || pv.web == nil {
				return
			}
			pv.loaded = false
			pv.failed = ""
		})
	})
	return pv
}

func (a *App) activePDF() *pdfui.State {
	g := a.focus
	if g == nil || g.active == "" || g.hexPreview[g.active] {
		return nil
	}
	d := a.docs[g.active]
	if d == nil || !d.pdf || d.err != nil {
		return nil
	}
	if pv := g.pdfViews[g.active]; pv != nil && pv.native != nil && pv.failed == "" {
		return pv.native
	}
	return nil
}

func (a *App) pdfPreview(g *group, d *doc) {
	pv := a.ensurePDFView(g, d)
	if pv.native != nil || pv.web != nil {
		a.sync(func() { a.loadPDFPreview(d, pv) })
	}
	on(a, func() string { return pv.failed }, func(failed string) {
		if pv.native != nil && failed == "" {
			pdfui.View(pv.native, pdfui.Host{
				Post:           a.post.Post,
				WriteClipboard: func(text string) { a.services.WriteClipboard(text) },
				OpenExternal: func(path string) {
					if err := mygo.Shell.OpenPath(path); err != nil {
						a.note(locales.MsgCouldNotOpen()+describeErr(err), true)
					}
				},
				ShowBytes: a.do(func() {
					if g.hexPreview == nil {
						g.hexPreview = map[string]bool{}
					}
					g.hexPreview[d.path] = true
				}),
				Translate: func(quote, contextText string, saveNote func(note string)) {
					a.do(func() { a.translateText(quote, contextText, saveNote) })()
				},
			}, func(el ui.Element) {
				el.OnShortcut(ui.Cmd, ui.KeyC, func() {
					pv.native.CopySelection(a.services.WriteClipboard)
				})
				a.groupFocusTo(g, func() { el.Focus() })
				a.followFocus(g, el)
			})
			return
		}
		if pv.web == nil || failed != "" {
			a.pdfFallback(g, d, pv, failed)
			return
		}
		view := ui.WebView(pv.web).Style(s.Grow(1), s.Width(s.Fill)).Label(locales.PdfPreview())
		a.groupFocusTo(g, pv.web.Focus)
		a.followFocus(g, view)
	})
}

func (a *App) loadPDFPreview(d *doc, pv *pdfView) {
	if pv.loaded && pv.path == d.path && pv.stamp == d.stamp {
		return
	}
	if pv.native != nil {
		doc, err := platform.OpenPDF(d.path)
		if err != nil {
			pv.failed = describeErr(err)
			pv.loaded, pv.path, pv.stamp = true, d.path, d.stamp
			return
		}
		pv.native.Reload(doc)
		pv.loaded, pv.path, pv.stamp, pv.failed = true, d.path, d.stamp, ""
		return
	}
	if pv.web == nil {
		return
	}
	page := pv.web.Page()
	if pv.loaded && pv.path == d.path {
		page.ReloadIgnoringCache()
	} else if err := page.LoadFile(d.path); err != nil {
		pv.failed = describeErr(err)
		pv.loaded, pv.path, pv.stamp = true, d.path, d.stamp
		return
	}
	pv.loaded, pv.path, pv.stamp, pv.failed = true, d.path, d.stamp, ""
}

func (a *App) pdfFallback(g *group, d *doc, pv *pdfView, failed string) {
	pal := theme.Of()
	pane := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(24), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).
		Focusable().FocusRing(false).Label(locales.PdfPreview())
	a.groupFocusTo(g, func() { pane.Focus() })
	a.followFocus(g, pane)
	pane.Children(func() {
		if failed != "" {
			ui.Text(locales.PdfLoadFailed()).Style(s.FontSize(widget.FontSize(14)), s.FontWeight(s.Semibold))
			ui.Text(failed).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted))
		} else {
			t := ui.Text(locales.PdfPreviewUnavailable()).Style(s.FontSize(widget.FontSize(13)), s.TextColor(pal.Muted))
			if pv.err != nil {
				t.Tooltip(pv.err.Error())
			}
		}
		ui.Textf("PDF · %s", widget.ByteSize(d.size)).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted), s.SingleLine(true))
		ui.Row().Style(s.Gap(8), s.Margin(4, 0, 0, 0), s.Align(s.Center)).Children(func() {
			if failed != "" && (pv.native != nil || pv.web != nil) {
				ui.PrimaryButton(locales.Retry()).OnClick(a.do(func() {
					pv.failed = ""
					pv.loaded = false
					a.reloadDoc(d)
				}))
			}
			ui.Button(locales.ProjectDefaultApp()).OnClick(a.do(func() {
				if err := mygo.Shell.OpenPath(d.path); err != nil {
					a.note(locales.MsgCouldNotOpen()+describeErr(err), true)
				}
			}))
			ui.Button(locales.ShowFileBytes()).OnClick(a.do(func() {
				if g.hexPreview == nil {
					g.hexPreview = map[string]bool{}
				}
				g.hexPreview[d.path] = true
			}))
		})
	})
}

func isExternalPDFURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto":
		return true
	}
	return false
}

func sameLocalFileURL(raw, path string) bool {
	u, err := url.Parse(raw)
	if err != nil || !strings.EqualFold(u.Scheme, "file") {
		return false
	}
	target := filepath.FromSlash(u.Path)
	if runtime.GOOS == "windows" && len(target) >= 3 && target[0] == '\\' && target[2] == ':' {
		target = target[1:]
	}
	cleanTarget, cleanPath := filepath.Clean(target), filepath.Clean(path)
	if cleanTarget == cleanPath {
		return true
	}
	if rt, err := filepath.EvalSymlinks(cleanTarget); err == nil {
		if rp, err := filepath.EvalSymlinks(cleanPath); err == nil {
			return rt == rp
		}
	}
	return false
}
