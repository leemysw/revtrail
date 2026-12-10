// INPUT: Git 等操作的结果与错误，右侧工具窗口条的通知按钮。
// OUTPUT: notify：IntelliJ 式通知，记入右侧 Notifications 工具窗口，未打开时弹出气泡并在铃铛上标未读；Notifications 工具窗口与气泡的绘制。
// POS: 应用内通知中心（系统通知在 notifications.go，状态栏的一行提示在 app.go 的 note）。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// notification is one of the Notifications tool window's, as an
// IntelliJ notification: its text, its links, and when it came.
type notification struct {
	msg     string
	isErr   bool
	actions []action
	at      time.Time
}

// noticeCenter is the state of the Notifications tool window, on the
// right stripe: the notifications, newest first, the one showing as a
// balloon while the window is hidden, and whether some came unseen.
type noticeCenter struct {
	list      []*notification
	balloon   *notification
	unread    bool
	unreadErr bool
	open      bool
	pct       float32 // Notifications' share of the right side's height above the Terminal
}

// maxNotifications is how many notifications the window keeps.
const maxNotifications = 100

// balloonTime is how long an information balloon shows; an error's
// stays until closed, as IntelliJ's sticky balloons.
const balloonTime = 10 * time.Second

// notify adds a notification, as IntelliJ's for what Git did or could
// not do: in the Notifications tool window, and as a balloon while that
// is hidden. Taking one of its actions dismisses it.
func (a *App) notify(msg string, isErr bool, actions ...action) {
	nc := &a.notices
	n := &notification{msg: msg, isErr: isErr, actions: actions, at: time.Now()}
	nc.list = slices.Insert(nc.list, 0, n)
	if len(nc.list) > maxNotifications {
		nc.list = nc.list[:maxNotifications]
	}
	if !nc.open {
		nc.balloon = n
		nc.unread = true
		nc.unreadErr = nc.unreadErr || isErr
	}
}

// dismissNotification takes n out of the window and its balloon.
func (a *App) dismissNotification(n *notification) {
	nc := &a.notices
	nc.list = slices.DeleteFunc(nc.list, func(m *notification) bool { return m == n })
	if nc.balloon == n {
		nc.balloon = nil
	}
}

// toggleNotifications shows or hides the Notifications tool window;
// shown, its notifications are seen and the balloon goes.
func (a *App) toggleNotifications() {
	nc := &a.notices
	nc.open = !nc.open
	if nc.open {
		nc.unread, nc.unreadErr, nc.balloon = false, false, nil
	}
}

// clearNotifications empties the window, as its Clear All.
func (a *App) clearNotifications() {
	a.notices = noticeCenter{open: a.notices.open, pct: a.notices.pct}
}

// notificationsStripeButton is the bell at the top of the right stripe,
// marked while notifications came unseen, red for an error among them.
func (a *App) notificationsStripeButton() {
	nc := &a.notices
	b := stripeButton(glyph.Bell, "Show Notifications", locales.Notifications(), a.flag(func() bool { return nc.open }), true).OnClick(a.do(a.toggleNotifications))
	b.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if !nc.unread {
			return
		}
		dot := s.Palette.Accent
		if nc.unreadErr {
			dot = theme.Of().Err
		}
		p.Fill(ui.Rect{X: r.X + r.W - 8, Y: r.Y + 3, W: 5, H: 5}, dot, 2.5)
	})
	ui.Watch(func() [2]bool { a.track(); return [2]bool{nc.unread, nc.unreadErr} }, func(_, _ [2]bool) { b.Repaint() })
}

// notificationsPanel is the Notifications tool window, as IntelliJ's:
// its title, options and Hide, then the notifications, newest first.
func (a *App) notificationsPanel() {
	pal := theme.Of()
	nc := &a.notices
	ui.Column().Key("notifications-window").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(pal.Sidebar)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(editorTabBarHeight), s.Padding(0, 6), s.Gap(toolWindowActionGap), s.Background(pal.TabBar), s.BorderColor(pal.Hairline), s.Align(s.Center), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			ui.Text(locales.Notifications()).Style(s.FontWeight(s.Bold), s.FontSize(widget.FontSize(12)), s.Padding(0, 6), s.SingleLine(true), s.NoShrink(true))
			ui.Box().Style(s.Grow(1))
			toolWindowAction(glyph.MoreVertical, locales.NotificationsOptions(), locales.NotificationsOptions(), 0, false).Menu(func(m *ui.Menu) {
				m.Item(locales.NotificationsClearAll()).Disabled(len(nc.list) == 0).OnClick(a.do(a.clearNotifications))
			})
			toolWindowAction(glyph.Minus, locales.NotificationsHide(), locales.NotificationsHide(), 0, false).OnClick(a.do(a.toggleNotifications))
		})
		a.when(func() bool { return len(nc.list) == 0 }, func() {
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(16)).Children(func() {
				ui.Text(locales.NotificationsEmpty()).Style(s.TextColor(pal.Muted), s.TextAlign(s.Center), s.MaxWidth(240))
			})
		}, func() {
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Label(locales.Notifications()).Children(func() {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					ui.For(func() []*notification { a.track(); return nc.list }, func(n *notification) *notification { return n }, func(n *notification) {
						hovered := ui.NewSignal(false)
						row := ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.BorderColor(pal.Separator), s.BorderWidth(0, 0, 1, 0))
						row.OnHover(hovered.Set)
						row.Children(func() { a.notificationBody(n, hovered.Get) })
					})
				})
			})
		})
	})
}

// notificationBalloon shows the newest notification over the editors'
// bottom right corner while the Notifications tool window is hidden, as
// IntelliJ's balloons: information for a while, an error until closed.
func (a *App) notificationBalloon() {
	c := ui.Current()
	nc := &a.notices
	on(a, func() *notification {
		if nc.open {
			return nil
		}
		return nc.balloon
	}, func(n *notification) {
		if n == nil {
			return
		}
		if !n.isErr {
			c.After(balloonTime, a.do(func() {
				if nc.balloon == n {
					nc.balloon = nil
				}
			}))
		}
		pal := theme.Of()
		ui.Column().Key("notification-balloon").Style(s.Position(s.Absolute), s.Right(stripeWidth+12), s.Bottom(12), s.Width(360), s.Padding(10, 12), s.Radius(8), s.Background(pal.Popover), s.BorderWidth(1), s.BorderColor(pal.PopoverEdge), s.Shadow(s.BoxShadow{X: 0, Y: 5, Blur: 18, Spread: 0, Color: theme.Shade(.24)})).
			Children(func() { a.notificationBody(n, func() bool { return true }) })
	})
}

// notificationBody is a notification's icon, text, time and links, with
// its close button where hovered.
func (a *App) notificationBody(n *notification, hovered func() bool) {
	pal := theme.Of()
	ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
		icon, tint := glyph.Bell, pal.Muted
		if n.isErr {
			icon, tint = glyph.ErrorMark, pal.Err
		}
		ui.Icon(icon).Style(s.Width(16), s.Height(16), s.NoShrink(true), s.TextColor(tint))
		ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Gap(6)).Children(func() {
			ui.Text(n.msg).Style(s.FontSize(widget.FontSize(13)), s.Width(s.Fill)).Selectable()
			if len(n.actions) == 0 {
				return
			}
			ui.Row().Style(s.Align(s.Stretch), s.Gap(12), s.Wrap(true)).Children(func() {
				for _, act := range n.actions {
					b := ui.ButtonBase().Key(act.label).Label(act.label).KeepFocus().Style(s.TextColor(s.Palette.Accent), s.Hover(s.Underline(true)))
					b.Children(func() {
						ui.Text(act.label).Style(s.FontSize(widget.FontSize(13)), s.SingleLine(true))
					})
					b.OnClick(a.do(func() {
						a.dismissNotification(n)
						act.fn()
					}))
				}
			})
		})
		ui.Column().Style(s.NoShrink(true), s.Align(s.End), s.Gap(4)).Children(func() {
			ui.Show(hovered, func() {
				toolWindowAction(glyph.CloseSmall, locales.NotificationsClose(), locales.NotificationsClose(), 0, false).Style(s.Height(18), s.MinWidth(18)).OnClick(a.do(func() { a.dismissNotification(n) }))
			})
			ui.Text(n.at.Format("15:04")).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Dim), s.SingleLine(true))
		})
	})
}
