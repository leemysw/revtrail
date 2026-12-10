// INPUT: App 的普通字段与 mygo 1.0 的信号、Show / DynamicOn。
// OUTPUT: 状态版本信号 rev 与 touch / track / afterChange / setPost，按状态重建的区域 live / on / when，绑定 text / flag / bind / bindFunc，窗口服务 services。
// POS: 应用层与 1.0 保留式界面之间的桥：*App 仍是普通字段，界面经 rev 得知它变了。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/platform"
)

// touch tells the view that the app's state changed: what reads it
// (track) shows it anew. Handlers end with it, as do results posted from
// the background (post).
func (a *App) touch() {
	if a.rev == nil {
		return
	}
	if a.touching {
		a.retouch = true
		return
	}
	a.touching = true
	defer func() { a.touching = false }()
	for range 4 {
		a.retouch = false
		a.afterChange()
		a.rev.Update(func(v uint64) uint64 { return v + 1 })
		if !a.retouch {
			return
		}
	}
}

// afterChange does what follows from the app's state whenever it
// changes, as each frame did before the view ran once.
func (a *App) afterChange() {
	a.syncIdleSaveSettings()
	a.syncJavaScript()
	a.syncTerminalSelection()
	a.syncFilter()
	for fn := range a.syncs {
		(*fn)()
	}
	if a.quick.open {
		a.rankQuick()
	}
	if a.recentPop.open {
		a.rankRecent()
	}
	if a.onTouch != nil {
		a.onTouch()
	}
}

// setPost runs what the background hands back on the UI thread with
// sched, each followed by touch.
func (a *App) setPost(sched platform.Scheduler) {
	a.post = platform.SchedulerFunc(func(fn func()) {
		sched.Post(func() {
			defer a.touch()
			fn()
		})
	})
}

// sync runs fn now and whenever the app's state changes, before the view
// follows it, while the region making it shows: for a view to keep its
// own state with the app's, as it did each frame.
func (a *App) sync(fn func()) {
	if a.syncs == nil {
		a.syncs = map[*func()]bool{}
	}
	a.syncs[&fn] = true
	ui.OnCleanup(func() { delete(a.syncs, &fn) })
	fn()
}

// track reads the app's state version, so that the binding, memo or
// region running follows the app's state.
func (a *App) track() {
	if a.rev != nil {
		a.rev.Get()
	}
}

// do returns fn ending with touch: a handler changing the app's state.
func (a *App) do(fn func()) func() {
	return func() {
		defer a.touch()
		fn()
	}
}

// live makes fn's elements, anew whenever the app's state changes: for a
// region that keeps no state of its own (no text being typed, no focus,
// no scroll), as a status bar.
func (a *App) live(fn func()) {
	ui.DynamicOn(func() uint64 { a.track(); return a.rev.Peek() }, func(uint64) { fn() })
}

// on makes fn's elements for key, a value of the app's state, anew as it
// changes: the shape of a region whose parts follow the state themselves.
func on[K comparable](a *App, key func() K, fn func(K)) {
	ui.DynamicOn(func() K { a.track(); return key() }, fn)
}

// when shows then while cond, a condition of the app's state, holds, and
// otherwise the other.
func (a *App) when(cond func() bool, then func(), otherwise ...func()) {
	ui.Show(func() bool { a.track(); return cond() }, then, otherwise...)
}

// text binds a text to the app's state.
func (a *App) text(fn func() string) func() string {
	return func() string { a.track(); return fn() }
}

// flag binds a condition to the app's state.
func (a *App) flag(fn func() bool) func() bool {
	return func() bool { a.track(); return fn() }
}

// services is a window's clipboard and browser, for handlers and menus.
type services struct{ c *ui.Context }

func (s services) WriteClipboard(text string) {
	if s.c != nil {
		s.c.WriteClipboard(text)
	}
}

func (s services) ReadClipboard() string {
	if s.c == nil {
		return ""
	}
	return s.c.Clipboard().Text()
}

func (s services) ReadClipboardData(formats ...transfer.Format) transfer.Data {
	if s.c == nil {
		return transfer.Data{}
	}
	return s.c.Clipboard().Data(formats...)
}

func (s services) OpenURL(url string) {
	if s.c != nil {
		s.c.OpenURL(url)
	}
}

// bindFunc makes a signal of what get reads of the app's state, for a
// control: it follows the state as it changes, and what the control
// changes it to goes to set, then the view follows.
func bindFunc[T comparable](a *App, get func() T, set func(T)) *ui.Signal[T] {
	sig := ui.NewSignal(ui.Untrack(get))
	ui.Watch(func() T { a.track(); return get() }, func(v, _ T) { sig.Set(v) })
	ui.Watch(sig.Get, func(v, _ T) {
		if v == ui.Untrack(get) {
			return
		}
		defer a.touch()
		set(v)
	})
	return sig
}

// bind makes a signal of *p, as bindFunc, running changed, if not nil,
// after a control changes it.
func bind[T comparable](a *App, p *T, changed func()) *ui.Signal[T] {
	return bindFunc(a, func() T { return *p }, func(v T) {
		*p = v
		if changed != nil {
			changed()
		}
	})
}

// scrollOf returns the scroll state *p, making it the first time: where a
// view kept in the app's state scrolls, as it is shown again.
func scrollOf(p **ui.ScrollState) *ui.ScrollState {
	if *p == nil {
		*p = ui.NewScrollState()
	}
	return *p
}
