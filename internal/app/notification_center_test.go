package app

import (
	"github.com/egoist/mygo/ui"
	"image/color"
	"testing"

	s "github.com/egoist/mygo/style"

	"revtrail/internal/theme"
	"revtrail/locales"
)

// What Git did goes to the Notifications tool window, as IntelliJ's: a
// balloon shows it for a while and the bell on the right stripe, always
// there, marks it; the window lists it until cleared.
func TestGitNotificationsGoToTheNotificationsToolWindow(t *testing.T) {
	h := newHarness(t, gitRepo(t, map[string]string{"a.txt": "a"}))
	h.readGit()
	if _, ok := h.tt.Find("Show Notifications"); !ok {
		t.Fatal("no Notifications button on the right stripe")
	}

	h.a.gitFetch() // no remote to fetch from
	h.frame()
	msg := locales.GitNoRemotes()
	if !h.tt.HasText(msg) || !h.a.notices.unread {
		t.Fatalf("no balloon %q (unread %v): %v", msg, h.a.notices.unread, h.tt.Texts())
	}
	if h.a.notice == msg {
		t.Fatal("the notification also shows in the status bar")
	}
	h.tt.Advance(balloonTime)
	h.frame()
	if h.tt.HasText(msg) {
		t.Fatal("the balloon did not hide")
	}

	if err := h.tt.Click("Show Notifications"); err != nil {
		t.Fatal(err)
	}
	h.frame()
	if !h.tt.HasText(msg) || h.a.notices.unread {
		t.Fatalf("the window does not list %q (unread %v): %v", msg, h.a.notices.unread, h.tt.Texts())
	}
	// Shown, the window takes new notifications without a balloon.
	h.a.notify("second", false)
	h.frame()
	if h.a.notices.balloon != nil || h.a.notices.unread || !h.tt.HasText("second") {
		t.Fatalf("balloon %v, unread %v", h.a.notices.balloon, h.a.notices.unread)
	}
	if err := h.tt.Click(locales.NotificationsOptions()); err != nil {
		t.Fatal(err)
	}
	if err := h.tt.ChooseMenuItem(locales.NotificationsClearAll()); err != nil {
		t.Fatal(err)
	}
	h.frame()
	if h.tt.HasText(msg) || !h.tt.HasText(locales.NotificationsEmpty()) {
		t.Fatalf("not cleared: %v", h.tt.Texts())
	}
}

// An error's balloon stays until closed, and taking a notification's
// action dismisses it.
func TestNotificationErrorsStayAndActionsDismiss(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a"}))
	ran := false
	h.a.notify("Git: it failed", true, action{"Show Output", func() { ran = true }})
	h.frame()
	h.tt.Advance(3 * balloonTime)
	h.frame()
	if !h.tt.HasText("Git: it failed") || !h.a.notices.unreadErr {
		t.Fatalf("the error's balloon hid: %v", h.tt.Texts())
	}
	if err := h.tt.Click("Show Output"); err != nil {
		t.Fatal(err)
	}
	h.frame()
	if !ran || len(h.a.notices.list) != 0 || h.tt.HasText("Git: it failed") {
		t.Fatalf("ran %v, left %d", ran, len(h.a.notices.list))
	}
}

// The right tool windows meet the editors at a line in the separator
// color, which drags; Notifications sit above a Terminal moved there.
func TestRightToolWindowsDivider(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a"}))
	h.open("a.txt")
	h.tt.SetDark(true)
	h.a.cfg.TerminalRight = true
	h.a.openTerminalWindow(panelTasks)
	if err := h.tt.Click("Show Notifications"); err != nil {
		t.Fatal(err)
	}
	h.frame()
	notes, ok1 := h.tt.Find(locales.NotificationsHide())
	tasks, ok2 := h.tt.Find(locales.TermHide())
	if !ok1 || !ok2 || notes.Y >= tasks.Y {
		t.Fatalf("Notifications at %+v (%v) are not above the Terminal at %+v (%v)", notes, ok1, tasks, ok2)
	}

	title, _ := h.tt.Find(locales.Notifications())
	y := title.Y + 200
	img := h.tt.Image()
	scale := float32(img.Bounds().Dx()) / harnessWidth
	line := -1
	for x := title.X - 20; x < title.X; x++ {
		if img.RGBAAt(int(x*scale), int(y*scale)) == rgba(theme.Dark.Separator) {
			line = int(x)
		}
	}
	if line < 0 {
		t.Fatal("no divider in the separator color left of the right tool windows")
	}
	before := h.a.term.rightPct
	h.tt.MoveTo(ui.Point{X: float32(line), Y: y})
	h.frame()
	h.tt.Press(ui.Point{X: float32(line), Y: y}, 0)
	h.tt.MoveTo(ui.Point{X: float32(line) - 100, Y: y})
	h.tt.Release(ui.Point{X: float32(line) - 100, Y: y})
	h.frame()
	if h.a.term.rightPct >= before || h.a.cfg.RightPanelPct != float64(h.a.term.rightPct) {
		t.Fatalf("the divider did not drag: %v -> %v", before, h.a.term.rightPct)
	}
}

// Dragging the Terminal's stripe button to the other stripe moves the
// tool window there, as IntelliJ's.
func TestDragTerminalButtonBetweenStripes(t *testing.T) {
	h := newHarness(t, writeTree(t, map[string]string{"a.txt": "a"}))
	drag := func(toX float32) {
		t.Helper()
		b, ok := h.tt.Find("Show Terminal")
		if !ok {
			t.Fatal("no Terminal button")
		}
		x, y := b.X+b.W/2, b.Y+b.H/2
		toY := float32(harnessHeight / 2)
		h.tt.Press(ui.Point{X: x, Y: y}, 0)
		for i := float32(1); i <= 4; i++ {
			h.tt.MoveTo(ui.Point{X: x + (toX-x)*i/4, Y: y + (toY-y)*i/4})
			h.frame()
		}
		h.tt.Release(ui.Point{X: toX, Y: toY})
		h.frame()
	}
	drag(harnessWidth - 16)
	if !h.a.cfg.TerminalRight || h.a.term.open {
		t.Fatalf("right %v, opened %v", h.a.cfg.TerminalRight, h.a.term.open)
	}
	if b, _ := h.tt.Find("Show Terminal"); b.X < harnessWidth-stripeWidth {
		t.Fatalf("the button is not on the right stripe: %+v", b)
	}
	drag(16)
	if h.a.cfg.TerminalRight {
		t.Fatal("dragged back, the Terminal stayed on the right")
	}
}

// The Terminal draws in the editor's background, as GoLand's.
func TestTerminalUsesTheEditorBackground(t *testing.T) {
	light, dark := terminalThemes()
	if light.Background != theme.Light.Editor || dark.Background != theme.Dark.Editor {
		t.Fatalf("backgrounds %v %v", light.Background, dark.Background)
	}
}

func rgba(c s.Color) color.RGBA {
	return color.RGBA{c.R, c.G, c.B, c.A}
}
