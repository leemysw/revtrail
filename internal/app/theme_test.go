package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"revtrail/internal/theme"
)

// Choosing a color theme in Settings › Appearance switches the active palette,
// updates the editor theme, and remembers the choice in config.
func TestAppearanceColorThemeSwitching(t *testing.T) {
	t.Cleanup(func() { theme.SetPreset(theme.PresetIntelliJ) })

	h := newHarness(t, writeTree(t, map[string]string{"main.go": "package main\n"}))
	h.a.settings.pane = "appearance"
	st := ui.NewTester(h.a.settingsView, 900, 680)
	st.Frame()

	for _, name := range []string{"IntelliJ", "YouMind", "Charcoal Atelier", "Juniper Smoke"} {
		if !st.HasText(name) {
			t.Fatalf("missing color theme option %q in Appearance pane: %q", name, st.Texts())
		}
	}

	presetsByID := map[string]theme.Preset{}
	for _, p := range theme.Presets() {
		presetsByID[p.ID] = p
	}

	prevEditorBg := h.a.theme.Background
	if err := st.Click("YouMind"); err != nil {
		t.Fatal(err)
	}
	st.Frame()
	h.frame()
	if h.a.cfg.ColorTheme != theme.PresetYouMind || theme.Dark.Editor != presetsByID[theme.PresetYouMind].Dark.Editor {
		t.Fatalf("cfg=%q dark.Editor=%+v, want %q", h.a.cfg.ColorTheme, theme.Dark.Editor, theme.PresetYouMind)
	}
	if h.a.theme.Background == prevEditorBg {
		t.Fatalf("window theme background did not update after switching to YouMind: %+v", h.a.theme.Background)
	}

	if err := st.Click("Charcoal Atelier"); err != nil {
		t.Fatal(err)
	}
	st.Frame()
	h.frame()
	if h.a.cfg.ColorTheme != theme.PresetAtelier || theme.Dark.Editor != presetsByID[theme.PresetAtelier].Dark.Editor {
		t.Fatalf("cfg=%q dark.Editor=%+v, want %q", h.a.cfg.ColorTheme, theme.Dark.Editor, theme.PresetAtelier)
	}

	if err := st.Click("Juniper Smoke"); err != nil {
		t.Fatal(err)
	}
	st.Frame()
	h.frame()
	if h.a.cfg.ColorTheme != theme.PresetJuniper || theme.Dark.Editor != presetsByID[theme.PresetJuniper].Dark.Editor {
		t.Fatalf("cfg=%q dark.Editor=%+v, want %q", h.a.cfg.ColorTheme, theme.Dark.Editor, theme.PresetJuniper)
	}

	if err := st.Click("IntelliJ"); err != nil {
		t.Fatal(err)
	}
	st.Frame()
	h.frame()
	if h.a.cfg.ColorTheme != theme.PresetIntelliJ || theme.Dark.Editor != presetsByID[theme.PresetIntelliJ].Dark.Editor {
		t.Fatalf("cfg=%q dark.Editor=%+v, want %q", h.a.cfg.ColorTheme, theme.Dark.Editor, theme.PresetIntelliJ)
	}
}
