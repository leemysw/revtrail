package widget

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/theme"
)

// Panes inside SplitPanes — including nested splits and overlays opened from
// them — must paint primary buttons in the window's Accent rather than
// inheriting the divider's hairline color.
func TestSplitPanesPreservesWindowAccentInPanesAndOverlays(t *testing.T) {
	var paneAccent, nestedAccent, overlayAccent style.Color
	size1 := ui.NewSignal[float32](200)
	size2 := ui.NewSignal[float32](0.5)
	tt := ui.NewTester(func() {
		win := ui.Current()
		win.SetTheme(ui.LightTheme())
		SplitPanes(ui.Split, size1, func() {
			ui.Text("Left")
		}, func() {
			paneAccent = ui.Current().Theme().Accent
			SplitPanes(ui.SplitPercent, size2, func() {
				ui.Text("InnerLeft")
			}, func() {
				nestedAccent = ui.Current().Theme().Accent
				ui.PrimaryButton("Save")
				ui.Overlay(func() {
					overlayAccent = ui.Current().Theme().Accent
					ui.Box().Style(style.Position(style.Absolute), style.Left(40), style.Top(40)).Children(func() {
						ui.PrimaryButton("ModalSave").Style(style.MinWidth(100), style.Height(32))
					})
				})
			})
		})
	}, 600, 400)
	tt.Frame()

	hairline := ui.LightTheme().Resolve(theme.Of().Hairline)
	want := ui.LightTheme().Accent
	if paneAccent == hairline || paneAccent != want {
		t.Fatalf("pane Accent = %+v, want window Accent %+v (hairline=%+v)", paneAccent, want, hairline)
	}
	if nestedAccent == hairline || nestedAccent != want {
		t.Fatalf("nested pane Accent = %+v, want window Accent %+v (hairline=%+v)", nestedAccent, want, hairline)
	}
	if overlayAccent == hairline || overlayAccent != want {
		t.Fatalf("overlay Accent = %+v, want window Accent %+v (hairline=%+v)", overlayAccent, want, hairline)
	}

	// Verify the rendered pixel of the modal PrimaryButton is actually the
	// window's Accent blue, not the divider's gray Hairline.
	rect, ok := tt.Find("ModalSave")
	if !ok {
		t.Fatal("ModalSave button not found")
	}
	img := tt.Image()
	scale := float32(img.Bounds().Dx()) / 600
	gotPx := img.RGBAAt(int((rect.X+6)*scale), int((rect.Y+6)*scale))
	wantPx := color.RGBA{want.R, want.G, want.B, want.A}
	if gotPx != wantPx {
		t.Fatalf("ModalSave pixel = %+v, want Accent %+v", gotPx, wantPx)
	}
}
