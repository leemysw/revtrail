// INPUT: config 的通知设置与任务/终端事件。
// OUTPUT: notifyEvent / clearNotificationBadges：桌面通知、提示音、Dock 徽章与弹跳。
// POS: 任务与终端后台事件的系统通知收口。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import "github.com/egoist/mygo"

type notifyKind uint8

const (
	notifyWaiting notifyKind = iota
	notifyDone
	notifyFailed
)

func (a *App) notifyEnabled(kind notifyKind) bool {
	if a.cfg == nil {
		return false
	}
	switch kind {
	case notifyWaiting:
		return a.cfg.NotifyWaiting
	case notifyDone:
		return a.cfg.NotifyDone
	case notifyFailed:
		return a.cfg.NotifyFailed
	default:
		return false
	}
}

// notifyEvent delivers a desktop notification and Dock attention cue when
// enabled by settings and the app is not currently active in the foreground.
func (a *App) notifyEvent(kind notifyKind, title, body string) {
	if !a.notifyEnabled(kind) {
		return
	}
	if a.notifySend != nil {
		a.notifySend(kind, title, body, a.cfg.NotifySound, a.cfg.DockBadge, a.cfg.BounceDock)
		return
	}
	if mygo.App.IsActive() {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		Title:  title,
		Body:   body,
		Silent: !a.cfg.NotifySound,
	})
	go func() { _ = n.Show() }()
	if a.cfg.DockBadge {
		a.notifyBadge++
		mygo.App.SetBadgeCount(a.notifyBadge)
	}
	if a.cfg.BounceDock {
		a.notifyBounceID = mygo.App.Dock.Bounce(kind == notifyFailed)
	}
}

// clearNotificationBadges resets any unread Dock badge and active bounce
// request once the user returns to the app or disables the badge setting.
func (a *App) clearNotificationBadges() {
	if a.notifyBadge != 0 {
		a.notifyBadge = 0
		if a.notifySend == nil {
			mygo.App.SetBadgeCount(0)
		}
	}
	if a.notifyBounceID != 0 {
		id := a.notifyBounceID
		a.notifyBounceID = 0
		if a.notifySend == nil {
			mygo.App.Dock.CancelBounce(id)
		}
	}
}
