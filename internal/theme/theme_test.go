package theme

import (
	"reflect"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// TestAllPresetsResolveWithoutAdaptiveOverflow verifies that loading every
// built-in preset stays well within mygo's 224 LightDark pair cap and resolves
// every Palette field to its exact Light and Dark colors.
func TestAllPresetsResolveWithoutAdaptiveOverflow(t *testing.T) {
	defer SetPreset(PresetIntelliJ)

	all := Presets()
	if len(all) != 4 {
		t.Fatalf("got %d presets, want 4", len(all))
	}

	for _, preset := range all {
		if got := SetPreset(preset.ID); got != preset.ID {
			t.Fatalf("SetPreset(%q) = %q", preset.ID, got)
		}
		lightTheme, _ := New(ui.LightTheme(), 1)
		darkTheme, _ := New(ui.DarkTheme(), 1)

		lv := reflect.ValueOf(Light)
		dv := reflect.ValueOf(Dark)
		av := reflect.ValueOf(*Of())
		pt := av.Type()

		for i := range av.NumField() {
			name := pt.Field(i).Name
			lc := lv.Field(i).Interface().(s.Color)
			dc := dv.Field(i).Interface().(s.Color)
			ac := av.Field(i).Interface().(s.Color)
			if !lc.IsSet() && name != "TabHover" {
				t.Errorf("%s light.%s is unset", preset.ID, name)
			}
			if !dc.IsSet() && name != "TabHover" {
				t.Errorf("%s dark.%s is unset", preset.ID, name)
			}
			if got := lightTheme.Resolve(ac); got != lc {
				t.Errorf("%s light.%s resolved to %+v, want %+v", preset.ID, name, got, lc)
			}
			if got := darkTheme.Resolve(ac); got != dc {
				t.Errorf("%s dark.%s resolved to %+v, want %+v (possible LightDark pair overflow)", preset.ID, name, got, dc)
			}
		}
	}
}

func TestPresetIDFallback(t *testing.T) {
	if got := PresetID(""); got != PresetIntelliJ {
		t.Fatalf("PresetID(\"\") = %q", got)
	}
	if got := PresetID("unknown"); got != PresetIntelliJ {
		t.Fatalf("PresetID(\"unknown\") = %q", got)
	}
	for _, id := range []string{PresetIntelliJ, PresetYouMind, PresetAtelier, PresetJuniper} {
		if got := PresetID(id); got != id {
			t.Fatalf("PresetID(%q) = %q", id, got)
		}
	}
}
