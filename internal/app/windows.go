// INPUT: 主窗口与欢迎窗口。
// OUTPUT: 两个窗口的显示同步与重新打开。
// POS: 主窗口 / 欢迎窗口的切换规则。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"sync/atomic"

	"github.com/egoist/mygo/ui"
)

// The app's two windows, as Xcode's: the main window while a folder is
// open, and the welcome window, which shows at launch, over the main
// window when asked for (⇧⌘1), and again once the folder closes. Closing
// the welcome window leaves the app running in the background.

// window is what windows does with a window: *mygo.Window, or a fake in
// tests.
type window interface {
	Show()
	Hide()
	Update(fn func())
}

type windows struct {
	a                       *App
	main, welcome           window
	mainShown, welcomeShown bool
	welcomeUp               atomic.Bool // the welcome window shows, for other goroutines
}

// sync shows and hides the windows as the app's state says: the app runs
// it as its state changes (App.onTouch). Both windows follow the state
// themselves.
func (w *windows) sync() {
	a := w.a
	// A folder or an open file makes the main window, with or without the
	// welcome window over it. Otherwise closing the welcome window leaves
	// the app with no window up, as Xcode does, rather than an empty one.
	wantMain := a.root != "" || len(a.docs) > 0
	wantWelcome := a.showWelcome
	// Show before hiding, so that the app always has a window up while it
	// switches from one to the other.
	if wantWelcome && !w.welcomeShown {
		w.welcome.Show()
	}
	if wantMain && !w.mainShown {
		w.main.Show()
	}
	if !wantMain && w.mainShown {
		w.main.Hide()
	}
	if !wantWelcome && w.welcomeShown {
		w.welcome.Hide()
	}
	w.mainShown, w.welcomeShown = wantMain, wantWelcome
	w.welcomeUp.Store(wantWelcome)
}

// closeWelcome is the welcome window's close button: it hides, and the app
// stays, as Xcode does. It reports whether the app should quit instead,
// where there is no Dock to bring it back from.
func (w *windows) closeWelcome(keepRunning bool) (quit bool) {
	w.a.showWelcome = false
	w.sync()
	return w.a.root == "" && !keepRunning
}

// reopen brings a window back when the app is activated with none showing,
// as by a click on its Dock icon.
func (w *windows) reopen() {
	if w.a.root == "" {
		w.a.showWelcome = true
	} else {
		w.mainShown = false // shown again
	}
	w.sync()
}

// welcomeView is the welcome window's content.
func (a *App) welcomeView() {
	a.appearance()
	for _, k := range []keyHit{{ui.Cmd | ui.Shift, ui.KeyN}, {ui.Cmd, ui.KeyO}, {ui.Cmd, ui.KeyComma}, {0, ui.KeyEscape}} {
		ui.Shortcut(k.m, k.k, func() {
			defer a.touch()
			switch k {
			case keyHit{ui.Cmd | ui.Shift, ui.KeyN}:
				a.host.OpenProjectWindow("")
			case keyHit{ui.Cmd, ui.KeyO}:
				a.openFolderDialog()
			case keyHit{ui.Cmd, ui.KeyComma}:
				a.host.OpenSettings()
			case keyHit{0, ui.KeyEscape}:
				if a.root != "" {
					a.showWelcome = false
				}
			}
		})
	}
	on(a, a.colorThemeKey, func(string) {
		a.welcomeWindow()
	})
}
