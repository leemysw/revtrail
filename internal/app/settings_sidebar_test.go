package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"revtrail/locales"
)

// A pane chosen in the sidebar shows at once, not when something else
// next changes.
func TestSettingsSidebarShowsThePaneClicked(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.go": "package a\n"}))
	h.a.settings.pane = "appearance"
	h.a.settings.sysFlagsLoaded = true // the fixture has no main loop to ask macOS on
	st := ui.NewTester(h.a.settingsView, 900, 680)
	st.Frame()
	for _, id := range []string{"editor", "terminal", "search", "about", "general"} {
		title := settingsPaneTitle(id)
		if id == "about" {
			title = "Revtrail"
		}
		if err := st.Click(title); err != nil {
			t.Fatal(err)
		}
		st.Frame()
		if h.a.settings.pane != id {
			t.Fatalf("clicking %q chose %q", title, h.a.settings.pane)
		}
		if want := paneMark[id]; !st.HasText(want) {
			t.Fatalf("clicking %q left its pane unshown: no %q in %q", title, want, st.Texts())
		}
	}
}

// paneMark is text only each pane shows.
var paneMark = map[string]string{
	"editor":   locales.MsgTypography(),
	"terminal": locales.MsgExternalTerminal(),
	"search":   locales.MsgIgnoredFolders(),
	"about":    locales.MsgFastFocusedReadingOfSourceCodeDrawnNatively(),
	"general":  locales.MsgRecentFolders(),
}
