// INPUT: mygo 窗口与原生对话框。
// OUTPUT: windowHost：实现 platform.Desktop（标题、对话框、废纸篓、剪贴板、窗口）。
// POS: App 与原生窗口之间的适配层。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"revtrail/locales"
)

// windowHost is the desktop around a project window: the window, its
// dialogs and menus, the system's trash and clipboard, and through main
// the app's other windows.
type windowHost struct {
	win *mygo.Window
	// own is set for a project window of its own, which takes the
	// welcome window's size while it has no folder. The first window
	// leaves that to the welcome window of its own, which wins tells
	// when it shows over it.
	own bool
	//lint:ignore U1000 used in project_tabs_darwin.go
	tabs    projectTabState
	wins    *windows
	welcome *mygo.Window
	// createProject opens a project window; setMenu builds the menu bar.
	createProject func(path string)
	setMenu       func()
	*settingsWindow
}

// projectTabState is what the window tab last showed, so that a frame
// only touches AppKit when it changes. Only macOS has window tabs.
//
//lint:ignore U1000 used in project_tabs_darwin.go
type projectTabState struct {
	title string
	count int
}

func newWindowHost(a *App, win *mygo.Window) *windowHost {
	h := &windowHost{win: win}
	h.settingsWindow = &settingsWindow{a: a, parent: h.dialogParent}
	return h
}

func (h *windowHost) SetTitle(title string) {
	h.win.SetTitle(title)
}

// SetWelcomeSize is only for a window that stays open to display the welcome page.
func (h *windowHost) SetWelcomeSize() {
	if !h.own {
		return
	}
	h.win.SetSize(welcomeWidth, welcomeHeight)
	h.win.SetResizable(false)
	h.win.SetMinimizable(false)
	h.win.SetMaximizable(false)
	h.win.Center()
}

func (h *windowHost) SetWorkspaceSize(width, height int) {
	if h.own {
		h.win.SetResizable(true)
		h.win.SetMinimizable(true)
		h.win.SetMaximizable(true)
	}
	h.win.SetSize(width, height)
	h.win.Center()
}

// dialogParent is the window in front, which dialogs go over.
func (h *windowHost) dialogParent() *mygo.Window {
	if h.wins != nil && h.welcome != nil && h.wins.welcomeUp.Load() {
		return h.welcome
	}
	return h.win
}

func (h *windowHost) pickOne(opts mygo.OpenDialogOptions) (string, error) {
	opts.Parent = h.dialogParent()
	paths, err := mygo.Dialog.Open(opts)
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

func (h *windowHost) PickFolder(initial string) (string, error) {
	return h.pickOne(mygo.OpenDialogOptions{Title: locales.MsgOpenFolder2(), Directory: true, DefaultPath: initial})
}

func (h *windowHost) PickFile() (string, error) {
	return h.pickOne(mygo.OpenDialogOptions{Title: locales.MsgOpenFile2()})
}

func (h *windowHost) PickNewFile(root string) (string, error) {
	return mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: h.win, Title: locales.MsgNewFile2(), DefaultPath: root, ButtonLabel: "Create"})
}

func (h *windowHost) ConfirmDirty(message string) (int, error) {
	result, err := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: h.win, Type: mygo.MessageWarning, Title: locales.MsgUnsavedChanges(),
		Message: message, Detail: locales.MsgDoYouWantToSaveYourChanges(),
		Buttons: []string{locales.MsgSave(), locales.DiscardChanges(), locales.Cancel()}, CancelButton: 2,
	})
	return result.Button, err
}

func (h *windowHost) TrashItem(path string) error     { return mygo.Shell.TrashItem(path) }
func (h *windowHost) CopyFiles(paths ...string) error { return mygo.Clipboard.WriteFiles(paths...) }
func (h *windowHost) CopyImage(png []byte) error      { return mygo.Clipboard.WriteImage(png) }
func (h *windowHost) SetAppearance(appearance string) { mygo.Theme.SetSource(themeSource(appearance)) }

func (h *windowHost) OpenProjectWindow(path string) bool {
	if h.createProject == nil {
		return false
	}
	h.createProject(path)
	return true
}

func (h *windowHost) CloseWindow() { h.win.Close() }

func (h *windowHost) RefreshMenu() {
	if h.setMenu != nil {
		h.setMenu()
	}
}

// settingsWindow is an app's settings window, one at a time, its sidebar
// over the desktop's material, as macOS's System Settings, and the font
// popover over it. Like IntelliJ's Settings dialog it opens centered over
// the window in front and stays with it, in its full-screen space too,
// and goes neither to a Space of its own nor to the Dock.
type settingsWindow struct {
	a              *App
	parent         func() *mygo.Window
	w, fontPopover *mygo.Window
}

func (s *settingsWindow) shown() bool { return s.w != nil && !s.w.IsDestroyed() }

func (s *settingsWindow) RefreshSettings() {
	if s.shown() {
		s.w.Update(func() {})
	}
}

func (s *settingsWindow) OpenSettings() {
	if s.shown() {
		s.w.Focus()
		return
	}
	a := s.a
	a.settings = settingsState{}
	s.w = mygo.NewWindow(mygo.WindowOptions{
		Title:                locales.Settings(),
		Width:                900,
		Height:               680,
		MinWidth:             620,
		MinHeight:            400,
		TitleBarStyle:        mygo.TitleBarHidden,
		TitleBarHeight:       settingsBarHeight,
		TrafficLightPosition: &mygo.Point{X: 20, Y: (settingsBarHeight - trafficLightSize) / 2},
		Vibrancy:             mygo.VibrancySidebar,
		Parent:               s.parent(),
		DisableMinimize:      true,
		DisableFullScreen:    true,
		Content:              ui.View(a.settingsView),
	})
	current := s.w
	go func() {
		apps, err := mygo.Shell.InstalledApps()
		if err != nil {
			return
		}
		for _, app := range apps {
			for name, id := range externalTerminalIDs {
				if app.ID != id {
					continue
				}
				data, err := mygo.Shell.FileIcon(app.Path, 36)
				if err != nil {
					continue
				}
				current.Update(func() {
					if s.w != current || current.IsDestroyed() {
						return
					}
					if icon, err := ui.DecodeBitmap(data); err == nil {
						if a.settings.terminalIcons == nil {
							a.settings.terminalIcons = make(map[string]*ui.Bitmap)
						}
						a.settings.terminalIcons[name] = icon
					}
				})
			}
		}
	}()
	if p := a.cfg.ExternalTerminalPath; p != "" {
		s.LoadTerminalIcon(p)
	}
}

func (s *settingsWindow) CloseSettings() {
	if s.shown() {
		s.w.Close()
	}
}

func (s *settingsWindow) LoadTerminalIcon(path string) {
	if !s.shown() {
		return
	}
	a, current := s.a, s.w
	go func() {
		data, err := mygo.Shell.FileIcon(path, 36)
		current.Update(func() {
			if s.w != current || current.IsDestroyed() || a.cfg.ExternalTerminalPath != path {
				return
			}
			if a.settings.terminalIcons == nil {
				a.settings.terminalIcons = make(map[string]*ui.Bitmap)
			}
			delete(a.settings.terminalIcons, "Custom App")
			if err == nil {
				if icon, err := ui.DecodeBitmap(data); err == nil {
					a.settings.terminalIcons["Custom App"] = icon
				}
			}
		})
	}()
}

func (s *settingsWindow) PickTerminalApp() {
	if !s.shown() {
		return
	}
	a, current := s.a, s.w
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: current, Title: locales.MsgChooseTerminalApp(), DefaultPath: "/Applications", Filters: []mygo.FileFilter{{Name: "Applications", Extensions: []string{"app"}}}})
		current.Update(func() {
			if s.w != current || current.IsDestroyed() {
				return
			}
			if err != nil {
				a.note(locales.MsgCouldNotChooseTerminalApp()+err.Error(), true)
				a.post.Post(func() {})
				return
			}
			if len(paths) == 0 {
				return
			}
			a.cfg.ExternalTerminalPath = paths[0]
			a.settingsChanged()
			s.LoadTerminalIcon(paths[0])
		})
	}()
}

func (s *settingsWindow) OpenFontPopover(anchor ui.Rect) {
	if !s.shown() {
		return
	}
	if s.fontPopover != nil && !s.fontPopover.IsDestroyed() {
		s.fontPopover.Close()
		return
	}
	a := s.a
	s.fontPopover = mygo.NewFlyout(mygo.FlyoutOptions{
		Parent: s.w, Anchor: mygo.Rectangle{X: int(anchor.X), Y: int(anchor.Y), Width: int(anchor.W), Height: int(anchor.H)},
		Placement: mygo.PlacementRightStart, Gap: 6, Width: 300, Height: 390,
		Focusable: true, Popover: true, Shadow: true, CornerRadius: 14,
		Content: ui.View(func() { a.fontPopover() }),
	})
	current := s.fontPopover
	current.OnClosed(func() {
		if s.fontPopover == current {
			s.fontPopover = nil
		}
		s.RefreshSettings()
	})
}

func (s *settingsWindow) CloseFontPopover() {
	if s.fontPopover != nil && !s.fontPopover.IsDestroyed() {
		s.fontPopover.Close()
	}
}
