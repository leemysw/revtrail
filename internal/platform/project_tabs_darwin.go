// INPUT: AppKit NSWindow 原生句柄与窗口标签组 API。
// OUTPUT: macOS 项目标签组与红绿灯位置的 AppKit 桥接函数。
// POS: 隔离 purego/objc 细节，使 internal/app 不直接调用 Objective-C 运行时。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

//go:build darwin

package platform

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// ProjectTabInfo describes one native tab member in an AppKit tab group.
type ProjectTabInfo struct {
	Handle uintptr
	Title  string
}

// ConfigureProjectTab opts a window into Revtrail's native project tab group.
func ConfigureProjectTab(w *mygo.Window) {
	win := objc.ID(w.NativeHandle())
	id := objc.ID(objc.GetClass("NSString")).Send(objc.RegisterName("stringWithUTF8String:"), "Revtrail.Project")
	win.Send(objc.RegisterName("setTabbingIdentifier:"), id)
	win.Send(objc.RegisterName("setTabbingMode:"), 0)
}

// PlaceTrafficLights positions the window's standard buttons centered inside
// toolbarHeight starting at x with pitch spacing.
func PlaceTrafficLights(w *mygo.Window, toolbarHeight, x, pitch, size float64) bool {
	type point struct{ X, Y float64 }
	type rect struct {
		point
		W, H float64
	}
	sel := objc.RegisterName
	win := objc.ID(w.NativeHandle())
	const fullScreen = 1 << 14
	if win == 0 || objc.Send[uint](win, sel("styleMask"))&fullScreen != 0 {
		return false
	}
	closeButton := win.Send(sel("standardWindowButton:"), 0)
	if closeButton == 0 {
		return false
	}
	container := closeButton.Send(sel("superview")).Send(sel("superview"))
	if container == 0 {
		return false
	}
	frame := objc.Send[rect](win, sel("frame"))
	bar := objc.Send[rect](container, sel("frame"))
	if bar.H != toolbarHeight || bar.Y != frame.H-toolbarHeight {
		bar.H, bar.Y = toolbarHeight, frame.H-toolbarHeight
		container.Send(sel("setFrame:"), bar)
	}
	for i := range 3 {
		button := win.Send(sel("standardWindowButton:"), i)
		at := point{x + float64(i)*pitch, (toolbarHeight - size) / 2}
		if button != 0 && objc.Send[rect](button, sel("frame")).point != at {
			button.Send(sel("setFrameOrigin:"), at)
		}
	}
	return true
}

// ProjectTabMembers returns the native handles of windows in w's tab group
// and the currently selected window handle.
func ProjectTabMembers(w *mygo.Window) (members []uintptr, selected uintptr) {
	id := objc.ID(w.NativeHandle())
	sel := objc.RegisterName
	group := id.Send(sel("tabGroup"))
	windows := group.Send(sel("windows"))
	count := int(windows.Send(sel("count")))
	if count == 0 {
		return []uintptr{uintptr(id)}, uintptr(id)
	}
	for i := range count {
		members = append(members, uintptr(windows.Send(sel("objectAtIndex:"), i)))
	}
	return members, uintptr(group.Send(sel("selectedWindow")))
}

// JoinProjectTab adds child to parent's native tab group and hides AppKit's
// built-in tab strip accessory.
func JoinProjectTab(parent, child *mygo.Window) {
	p, w := objc.ID(parent.NativeHandle()), objc.ID(child.NativeHandle())
	group := p.Send(objc.RegisterName("tabGroup"))
	if group != w.Send(objc.RegisterName("tabGroup")) {
		p.Send(objc.RegisterName("addTabbedWindow:ordered:"), w, 1)
		hideSystemProjectTabs(p)
		hideSystemProjectTabs(w)
	}
}

func hideSystemProjectTabs(w objc.ID) {
	sel := objc.RegisterName
	controllers := w.Send(sel("titlebarAccessoryViewControllers"))
	for i := 0; i < int(controllers.Send(sel("count"))); i++ {
		vc := controllers.Send(sel("objectAtIndex:"), i)
		if vc.Send(sel("layoutAttribute")) == 4 && vc.Send(sel("isHidden")) == 0 {
			vc.Send(sel("setHidden:"), true)
			vc.Send(sel("view")).Send(sel("setHidden:"), true)
		}
	}
}

// HideSystemProjectTabs hides AppKit's bottom titlebar tab strip on w.
func HideSystemProjectTabs(w *mygo.Window) {
	hideSystemProjectTabs(objc.ID(w.NativeHandle()))
}

// SetProjectTabTitle sets the native NSWindowTab title of w.
func SetProjectTabTitle(w *mygo.Window, title string) {
	sel := objc.RegisterName
	ns := objc.ID(objc.GetClass("NSString")).Send(sel("stringWithUTF8String:"), title)
	objc.ID(w.NativeHandle()).Send(sel("tab")).Send(sel("setTitle:"), ns)
}

// ProjectTabGroupInfo lists the tabs in w's tab group and the active index.
func ProjectTabGroupInfo(w *mygo.Window) (tabs []ProjectTabInfo, active int) {
	sel := objc.RegisterName
	id := objc.ID(w.NativeHandle())
	group := id.Send(sel("tabGroup"))
	windows := group.Send(sel("windows"))
	count := int(windows.Send(sel("count")))
	tabs = make([]ProjectTabInfo, count)
	active = -1
	for i := range count {
		member := windows.Send(sel("objectAtIndex:"), i)
		if member == id {
			active = i
		}
		name := member.Send(sel("tab")).Send(sel("title"))
		if name.Send(sel("length")) == 0 {
			name = member.Send(sel("title"))
		}
		tabs[i] = ProjectTabInfo{
			Handle: uintptr(member),
			Title:  objc.Send[string](name, sel("UTF8String")),
		}
	}
	return tabs, active
}

// SelectProjectTab selects handle within w's tab group.
func SelectProjectTab(w *mygo.Window, handle uintptr) {
	sel := objc.RegisterName
	group := objc.ID(w.NativeHandle()).Send(sel("tabGroup"))
	group.Send(sel("setSelectedWindow:"), objc.ID(handle))
}

// CloseProjectTab sends performClose: to the tab window identified by handle.
func CloseProjectTab(handle uintptr) {
	objc.ID(handle).Send(objc.RegisterName("performClose:"), objc.ID(0))
}

// DetachProjectTab moves handle out of w's tab group into a new window.
func DetachProjectTab(w *mygo.Window, handle uintptr) {
	sel := objc.RegisterName
	group := objc.ID(w.NativeHandle()).Send(sel("tabGroup"))
	id := objc.ID(handle)
	group.Send(sel("setSelectedWindow:"), id)
	id.Send(sel("moveTabToNewWindow:"), objc.ID(0))
}

// ReorderProjectTab moves handle beside targetHandle in w's tab group.
func ReorderProjectTab(w *mygo.Window, handle, targetHandle uintptr, before bool) {
	sel := objc.RegisterName
	self := objc.ID(w.NativeHandle())
	group := self.Send(sel("tabGroup"))
	id := objc.ID(handle)
	order := 1
	if before {
		order = -1
	}
	group.Send(sel("removeWindow:"), id)
	objc.ID(targetHandle).Send(sel("addTabbedWindow:ordered:"), id, order)
	id.Send(sel("tabGroup")).Send(sel("setSelectedWindow:"), self)
}

// SameProjectTabGroup reports whether a and b belong to the same native tab group.
func SameProjectTabGroup(a, b *mygo.Window) bool {
	sel := objc.RegisterName
	return objc.ID(a.NativeHandle()).Send(sel("tabGroup")) == objc.ID(b.NativeHandle()).Send(sel("tabGroup"))
}
