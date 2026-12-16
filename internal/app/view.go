// INPUT: App 全部状态。
// OUTPUT: view：窗口界面的总构建、全局快捷键分派与编辑器按键绑定。
// POS: 界面的根；新面板从这里挂入。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/mergeui"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// editorBindings take from the editor the keys that are the app's.
func editorBindings() []editor.Binding {
	none := func(m ui.Modifiers, k ui.Key) editor.Binding {
		return editor.Binding{Mods: m, Key: k, Command: editor.NoCommand}
	}
	bs := []editor.Binding{
		none(ui.Cmd|ui.Shift, ui.KeyM),
		none(ui.Alt|ui.Cmd, ui.KeyO),
		none(ui.Cmd|ui.Shift, ui.KeyB),
		none(0, ui.KeyF6),
		none(ui.Shift, ui.KeyF6),
		none(0, ui.KeyF8),
		none(ui.Shift, ui.KeyF8),
		none(ui.Ctrl, ui.KeyG),
		none(ui.Cmd, ui.KeyW),
		none(ui.Cmd, ui.KeyS),
		none(ui.Cmd|ui.Shift, ui.KeyS),
		none(ui.Cmd, ui.KeyO),
		none(ui.Cmd, ui.KeyE), // Recent Files, as IntelliJ
		none(ui.Cmd, ui.KeyN),
		none(ui.Cmd|ui.Shift, ui.KeyN),
		none(ui.Cmd, ui.KeyP),
		none(ui.Cmd, ui.KeyB),
		none(ui.Cmd|ui.Shift, ui.KeyP),
		none(ui.Cmd|ui.Shift, ui.KeyA),
		none(ui.Cmd, ui.KeyF12),
		none(ui.Cmd|ui.Shift, ui.KeyO),
		none(ui.Cmd|ui.Shift, ui.KeyF),
		none(ui.Cmd|ui.Shift, ui.KeyV),
		none(ui.Cmd|ui.Shift, ui.KeyC),
		none(ui.Cmd, ui.KeyBackslash),
		none(ui.Cmd|ui.Shift, ui.KeyD),
		none(ui.Ctrl, ui.KeyTab),
		none(ui.Ctrl|ui.Shift, ui.KeyTab),
		none(ui.Ctrl, ui.KeyMinus),
		none(ui.Ctrl|ui.Shift, ui.KeyMinus),
	}
	for k := ui.Key1; k <= ui.Key9; k++ {
		bs = append(bs, none(ui.Cmd, k))
	}
	// IntelliJ's keys replace these.
	idea := ideaEditorBindings()
	bs = slices.DeleteFunc(bs, func(b editor.Binding) bool {
		return slices.ContainsFunc(idea, func(i editor.Binding) bool { return i.Mods == b.Mods && i.Key == b.Key })
	})
	bs = append(bs, idea...)
	if runtime.GOOS != "darwin" {
		// Back and forward, as VS Code on Windows; the editor would move
		// by subwords.
		bs = append(bs, none(ui.Alt, ui.KeyLeft), none(ui.Alt, ui.KeyRight),
			none(ui.Ctrl, ui.KeyPageUp), none(ui.Ctrl, ui.KeyPageDown))
	}
	return bs
}

// startTime is when the process started, for the startup trace.
var startTime = time.Now()

var startTrace = os.Getenv("REVTRAIL_TRACE_STARTUP") != ""

func (a *App) view() {
	c := ui.Current()
	if startTrace {
		startTrace = false
		a.logf("startup: first frame built %v after process start", time.Since(startTime).Round(time.Millisecond))
	}
	a.services = services{c}
	a.appearance()
	vibrant := c.Vibrancy()
	c.Root().Style(s.Dynamic(func() s.Attr {
		if vibrant.Get() {
			return s.Background(s.Transparent)
		}
		return s.Attr{}
	}))
	// Cmd held makes hovers links to definitions; letting it go ends one.
	ui.Watch(func() bool { return c.Modifiers()&ui.Cmd != 0 }, func(cmd, _ bool) {
		a.hover.cmd = cmd
		if !cmd {
			a.hideLink()
		}
	})
	a.shortcuts()
	type rootKey struct {
		welcome    bool
		colorTheme string
	}
	on(a, func() rootKey {
		return rootKey{welcome: a.welcomeOnly(), colorTheme: a.colorThemeKey()}
	}, func(k rootKey) {
		if k.welcome {
			// The primary main window hides without a folder; its welcome
			// window and folderless project windows show these actions.
			a.welcomeWindow()
			return
		}
		a.workbench()
	})
}

// welcomeOnly reports whether the window shows the welcome actions alone:
// the primary main window without a folder.
func (a *App) welcomeOnly() bool {
	return a.root == "" && a.hasWelcome && len(a.docs) == 0
}

// workbench is the window of a project: its bars, panes, and what opens
// over them.
func (a *App) workbench() {
	a.sidebarSize = ui.NewSignal(a.sidebarW)
	progress := ui.AnimateTo(func() float32 {
		if a.track(); a.sidebarOff || a.root == "" {
			return 0
		}
		return 1
	}, ui.Animation{Spring: ui.SpringOptions{Duration: 250 * time.Millisecond}})
	ui.Watch(func() float32 { return min(max(progress.Get(), 0), 1) }, func(p, _ float32) {
		a.sidebarSize.Set(a.sidebarW * p)
	})
	ui.Watch(a.sidebarSize.Get, func(w, _ float32) {
		if a.sidebarOff || !progress.Settled() || progress.Peek() != 1 || w == a.sidebarW {
			return
		}
		a.sidebarW = w
		a.cfg.SidebarWidth = w
		a.saveConfigSoon()
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.toolbar()
		a.projectTabBar()
		ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Stretch)).Children(func() {
			a.when(func() bool { return a.root != "" }, a.toolWindowBar)
			area := ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill))
			a.toolWindowDropArea(area)
			area.Children(func() {
				a.editorsAndPanel(func() {
					ui.Show(func() bool { return progress.Get() > 0 }, func() {
						widget.SplitPanes(ui.Split, a.sidebarSize, a.navigatorPane, a.editorArea).Style(s.Width(s.Fill), s.Height(s.Fill))
					}, a.editorArea)
				})
			})
			a.when(func() bool { return a.root != "" }, func() {
				a.rightToolWindowBar()
				a.notificationBalloon()
			})
		})
		a.statusBar()
	})
	on(a, func() *pushWindow { return a.git.push }, func(w *pushWindow) {
		if w != nil {
			a.pushPanel(w)
		}
	})
	on(a, func() *mergeui.Window { return a.git.merge }, func(m *mergeui.Window) {
		if m != nil {
			a.mergePanel(m)
		}
	})
	on(a, func() *termDialog { return a.term.dialog }, func(d *termDialog) {
		if d != nil {
			a.terminalDialog()
		}
	})
	a.when(func() bool { return a.quick.open || a.find.open }, a.searchPopup)
	a.when(func() bool { return a.recentPop.open }, a.recentFilesPopup)
	on(a, func() int {
		switch {
		case a.projectPicker.open:
			return 1
		case a.git.picker.open:
			return 2
		}
		return 0
	}, func(k int) {
		switch k {
		case 1:
			a.projectPickerPanel()
		case 2:
			a.branchPickerPanel()
		}
	})
	on(a, a.modalKey, func(k any) {
		switch k := k.(type) {
		case *confirmation:
			k.dialog(a.do)
		case *gitPrompt:
			a.gitPromptModal()
		case *refactorPopup:
			a.refactorPopupView()
		case *translateState:
			a.translateModal()
		case *defChoices:
			a.usagesPopupView()
		case *gitChoiceDialog:
			a.gitChoiceModal()
		case *remotesDialog:
			a.remotesModal()
		case *cloneDialog:
			a.cloneModal()
		case *rebaseDialog:
			a.rebaseModal()
		case string:
			switch k {
			case "stashes":
				a.stashesModal()
			case "compare":
				a.compareBranchesModal()
			case "history":
				a.fileHistoryModal()
			case "trust":
				q := confirmation{
					message: locales.TrustFolderQuestion(), detail: locales.TrustBanner(filepath.Base(a.root)),
					actions: []action{
						{locales.TrustFolder(), a.trust},
						{locales.NotNow(), func() {
							a.trustAsk, a.trustDismissed = false, true
							a.afterTrust = nil
						}},
					},
				}
				q.dialog(a.do)
			}
		}
	})
}

// modalKey is the modal open over the window, the first of them that is:
// what it is, or a pointer to its state, so that another one shows anew.
func (a *App) modalKey() any {
	switch {
	case a.confirm != nil:
		if a.confirm.inWindow {
			return a.confirm
		}
	case a.actionConfirm != nil:
		return a.actionConfirm
	case a.git.prompt != nil:
		return a.git.prompt
	case a.refactorPopup != nil:
		return a.refactorPopup
	case a.translate != nil:
		return a.translate
	case a.choices != nil:
		return a.choices
	case a.git.choice != nil:
		return a.git.choice
	case a.git.remoteDialog != nil:
		return a.git.remoteDialog
	case a.git.clone != nil:
		return a.git.clone
	case a.git.rebase != nil:
		return a.git.rebase
	case a.git.stashes.open:
		return "stashes"
	case a.git.compare.open:
		return "compare"
	case a.git.fileHistory.open:
		return "history"
	case a.trustAsk:
		return "trust"
	}
	return nil
}

// hasModalOpen reports whether any overlay dialog or modal picker is open
// and should block window-level shortcuts.
func (a *App) hasModalOpen() bool {
	return a.git.push != nil ||
		a.git.merge != nil ||
		a.term.dialog != nil ||
		a.actionConfirm != nil ||
		a.confirm != nil ||
		a.translate != nil ||
		a.trustAsk ||
		a.quick.open ||
		a.recentPop.open ||
		a.find.open ||
		a.git.picker.open ||
		a.projectPicker.open ||
		a.git.prompt != nil ||
		a.refactorPopup != nil ||
		a.choices != nil ||
		a.git.choice != nil ||
		a.git.remoteDialog != nil ||
		a.git.clone != nil ||
		a.git.rebase != nil ||
		a.git.stashes.open ||
		a.git.compare.open ||
		a.git.fileHistory.open
}

// keyHit is a key with its modifiers.
type keyHit struct {
	m ui.Modifiers
	k ui.Key
}

// shortcuts takes the app's keys wherever the focus is: each key that
// handleKeys asks for runs it, with the state of the app as it is then.
func (a *App) shortcuts() {
	var keys []keyHit
	collect := func(m ui.Modifiers, k ui.Key) bool {
		if h := (keyHit{m, k}); !slices.Contains(keys, h) {
			keys = append(keys, h)
		}
		return false
	}
	a.handleKeys(collect, true, false)
	a.handleKeys(collect, false, false)
	a.handleKeys(collect, false, true)
	for _, h := range keys {
		ui.Shortcut(h.m, h.k, func() {
			defer a.touch()
			hit := func(m ui.Modifiers, k ui.Key) bool { return h == keyHit{m, k} }
			if a.welcomeOnly() {
				a.handleKeys(hit, false, true)
			} else if !a.hasModalOpen() {
				a.handleKeys(hit, a.term.open && a.term.focused, false)
			}
		})
	}
}

// handleKeys runs what key, pressed, asks for: inTerm while a terminal
// has the keyboard, welcome in a window of the welcome actions alone.
func (a *App) handleKeys(key func(ui.Modifiers, ui.Key) bool, inTerm, welcome bool) {
	if welcome {
		switch {
		case key(ui.Cmd|ui.Shift, ui.KeyN):
			a.host.OpenProjectWindow("")
		case key(ui.Cmd, ui.KeyO):
			a.openFolderDialog()
		case key(ui.Cmd, ui.KeyW):
			a.host.CloseWindow()
		}
		return
	}
	// While a terminal has the keyboard, the shell gets the keys with
	// Control and Alt: the app asks for none of them, as asking takes
	// the key (Alt+Left moves by words there, Control+- undoes).
	if inTerm {
		sessionMods := ui.Cmd
		if runtime.GOOS != "darwin" {
			sessionMods = ui.Ctrl | ui.Shift
		}
		switch {
		case key(sessionMods, ui.KeyT):
			a.newTerminalTab()
			return
		case key(sessionMods, ui.KeyW):
			if t := a.term.current(); t != nil {
				a.closeTermTab(t)
			}
			return
		case key(ui.Cmd|ui.Shift, ui.KeyD):
			a.splitTerminal(termDown)
			return
		case key(ui.Cmd, ui.KeyD):
			a.splitTerminal(termRight)
			return
		case key(ui.Cmd|ui.Shift, ui.KeyBracketRight):
			a.cycleTerminal(1)
			return
		case key(ui.Cmd|ui.Shift, ui.KeyBracketLeft):
			a.cycleTerminal(-1)
			return
		case key(ui.Shift, ui.KeyEscape):
			a.hideTerminal()
			return
		}
	}
	switch {
	case key(ui.Cmd|ui.Shift, ui.KeyY):
		a.toggleTerminal()
	case key(ui.Cmd|ui.Shift, ui.Key1):
		a.showWelcome = true
	case key(ui.Cmd|ui.Shift, ui.KeyP):
		a.openPalette()
	case key(ui.Cmd, ui.KeyT):
		if a.git.root != "" {
			a.reviewUpdate()
		} else {
			a.openQuickPanel("#")
		}
	case key(ui.Ctrl, ui.KeyBackquote):
		a.toggleTerminal()
	case key(ui.Cmd, ui.KeyBackslash):
		if inTerm {
			a.splitTerminal(termRight)
		} else {
			a.splitActive(sideRight)
		}
	case key(ui.Cmd|ui.Shift, ui.KeyBackslash):
		a.splitActive(sideBottom)
	}
	for _, cmd := range commands() {
		if cmd.shortcutKey == 0 || (inTerm && ((cmd.shortcutMods&ui.Ctrl != 0 && cmd.shortcutKey != ui.KeyBackquote) || cmd.shortcutKey == ui.KeyW)) {
			continue
		}
		hit := key(cmd.shortcutMods, cmd.shortcutKey)
		for _, k := range commandAliases[cmd.name] {
			hit = hit || !inTerm && key(k.m, k.k)
		}
		if hit {
			cmd.run(a)
		}
	}
	if inTerm {
		return
	}
	back := key(ui.Ctrl|ui.Cmd, ui.KeyLeft)
	fwd := key(ui.Ctrl|ui.Cmd, ui.KeyRight)
	next := false
	prev := false
	if runtime.GOOS == "darwin" {
		next = key(ui.Cmd|ui.Shift, ui.KeyBracketRight) || next
		prev = key(ui.Cmd|ui.Shift, ui.KeyBracketLeft) || prev
	} else {
		back = key(ui.Alt, ui.KeyLeft) || back
		fwd = key(ui.Alt, ui.KeyRight) || fwd
		next = key(ui.Ctrl, ui.KeyPageDown) || next
		prev = key(ui.Ctrl, ui.KeyPageUp) || prev
	}
	switch {
	case back:
		a.goBack()
	case fwd:
		a.goForward()
	case next:
		a.cycleTab(1)
	case prev:
		a.cycleTab(-1)
	}
	if key(ui.Cmd, ui.KeyF) {
		if st := a.activeEditor(); st != nil {
			st.Run(editor.Find)
		} else if pv := a.activePDF(); pv != nil {
			pv.OpenFind()
		}
	}
	if key(ui.Cmd, ui.KeyEqual) {
		if pv := a.activePDF(); pv != nil {
			pv.ZoomIn()
		}
	}
	if key(ui.Cmd, ui.KeyMinus) {
		if pv := a.activePDF(); pv != nil {
			pv.ZoomOut()
		}
	}
	if key(0, ui.KeyEscape) {
		if a.navigator == navFiles && !a.sidebarOff && !a.quick.open && !false {
			if a.filter.speed.active() || a.filter.field.Focused() || a.filtering() {
				a.filter.speed = treeSearch{}
				a.filter.query = ""
				a.filter.toList = true
			}
		}
		a.choices = nil
		if !a.quick.open {
			a.git.peek = nil
		}
	}
}
