package app

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"revtrail/internal/annotations"
	"revtrail/internal/theme"
	"revtrail/locales"
)

// An HTML file has IntelliJ's preview layouts; without a window to put a
// web view in, as in tests, the preview says it cannot show.
func TestHTMLFileOffersPreview(t *testing.T) {
	root := gitRepo(t, map[string]string{"page.html": "<h1>Hello</h1>\n"})
	h := newHarness(t, root)
	d := h.open("page.html")
	h.frame()
	if err := h.tt.Click("Preview Only"); err != nil {
		t.Fatalf("no Preview Only button: %v", err)
	}
	h.frame()
	if !h.tt.HasText("The preview cannot show here") {
		t.Fatalf("preview pane missing: %q", h.tt.Texts())
	}
	h.a.closeTab(h.a.focus, d.path)
	if d.html != nil {
		t.Fatal("closing the tab kept the preview")
	}
}

func TestHTMLAnnotationsPersistEditDeleteAndScript(t *testing.T) {
	root := writeTree(t, map[string]string{
		"report.html": "<!doctype html><html><body><p>Alpha beta gamma delta.</p></body></html>",
	})
	h := newHarness(t, root)
	path := filepath.Join(root, "report.html")
	d := &doc{path: path, name: "report.html"}

	hv := newHTMLView()
	hv.ensureAnnotationsLoaded(d)
	if len(hv.annots) != 0 {
		t.Fatalf("expected 0 initial annotations, got %d", len(hv.annots))
	}

	e := hv.addAnnotation(d, htmlSelection{
		Quote:  "beta gamma",
		Prefix: "Alpha ",
		Suffix: " delta.",
		Offset: 6,
	}, annotations.Purple, "Important takeaway")
	if e.Kind != annotations.KindHTML || e.Color != annotations.Purple || e.Note != "Important takeaway" {
		t.Fatalf("unexpected entry: %+v", e)
	}
	if !hv.annotSidebar.Peek() {
		t.Fatal("adding an annotated highlight should open the sidebar")
	}

	// Reload into a fresh htmlView to verify local persistence.
	hv2 := newHTMLView()
	hv2.ensureAnnotationsLoaded(d)
	if len(hv2.annots) != 1 || hv2.annots[0].ID != e.ID || hv2.annots[0].Quote != "beta gamma" {
		t.Fatalf("reloaded annotations mismatch: %+v", hv2.annots)
	}

	// Verify generated DOM highlight script safely encodes theme CSS and entry data.
	script := htmlRenderHighlightsScript(hv2.annots, e.ID, theme.For(false), true)
	for _, want := range []string{
		"color:inherit!important",
		"data-revtrail-annot",
		`"clearSel":true`,
		`"quote":"beta gamma"`,
		`"note":"Important takeaway"`,
	} {
		if !strings.Contains(script, want) {
			t.Errorf("highlight script missing %q", want)
		}
	}

	// Update and delete via htmlView.
	hv2.updateAnnotation(d, e.ID, annotations.Green, "Updated note")
	if hv2.annots[0].Color != annotations.Green || hv2.annots[0].Note != "Updated note" {
		t.Fatalf("update did not apply: %+v", hv2.annots[0])
	}
	hv2.deleteAnnotation(d, e.ID)
	if len(hv2.annots) != 0 {
		t.Fatalf("expected 0 annotations after delete, got %d", len(hv2.annots))
	}
	loaded, err := annotations.Load(path)
	if err != nil || len(loaded) != 0 {
		t.Fatalf("expected annotations removed on disk, err=%v loaded=%+v", err, loaded)
	}
	_ = h
}

func TestHTMLPreviewToolbarAndSidebarUI(t *testing.T) {
	root := writeTree(t, map[string]string{
		"page.html": "<html><body><p>Hello HTML reader</p></body></html>",
	})
	h := newHarness(t, root)
	path := filepath.Join(root, "page.html")
	d := &doc{path: path, name: "page.html"}
	hv := newHTMLView()
	hv.ensureAnnotationsLoaded(d)
	hv.addAnnotation(d, htmlSelection{Quote: "Hello HTML reader", Offset: 0}, annotations.Yellow, "Note body")
	hv.annotSidebar.Set(false)

	tt := ui.NewTester(func() {
		h.a.htmlPreviewLayout(h.a.focus, d, hv, func() {
			ui.Box().Style().Children(func() { ui.Text("WebViewStub") })
		})
	}, 960, 640)
	tt.Frame()

	if !tt.HasText(locales.AnnotTitle()) || !tt.HasText(locales.AnnotAddNote()) || !tt.HasText(locales.TranslateAction()) {
		t.Fatalf("missing HTML toolbar controls: %q", tt.Texts())
	}
	if err := tt.Click(locales.AnnotTitle()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !hv.annotSidebar.Peek() {
		t.Fatal("clicking Highlights & Notes should open the HTML sidebar")
	}
	if !tt.HasText("Hello HTML reader") || !tt.HasText("Note body") {
		t.Fatalf("sidebar did not show HTML annotation: %q", tt.Texts())
	}
}
