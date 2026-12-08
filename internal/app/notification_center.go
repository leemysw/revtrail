// INPUT: Git 等操作的结果与错误，右侧工具窗口条的通知按钮。
// OUTPUT: notify：IntelliJ 式通知，记入右侧 Notifications 工具窗口，未打开时弹出气泡并在铃铛上标未读；Notifications 工具窗口与气泡的绘制。
// POS: 应用内通知中心（系统通知在 notifications.go，状态栏的一行提示在 app.go 的 note）。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"slices"
	"time"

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
	list         []*notification
	balloon      *notification
	balloonUntil time.Time // when an information balloon hides; zero until it shows
	unread       bool
	unreadErr    bool
	open         bool
	pct          float32 // Notifications' share of the right side's height above the Terminal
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
		nc.balloon, nc.balloonUntil = n, time.Time{}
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
func (a *App) notificationsStripeButton(c *ui.Context) {
	nc := &a.notices
	b := stripeButton(c, glyph.Bell, "Show Notifications", locales.Notifications(), nc.open, true).OnClick(a.toggleNotifications)
	if !nc.unread {
		return
	}
	dot := c.Theme().Accent
	if nc.unreadErr {
		dot = theme.Of(c).Err
	}
	b.DrawOver(func(p *ui.Painter, r ui.Rect) {
		p.Fill(ui.Rect{X: r.X + r.W - 8, Y: r.Y + 3, W: 5, H: 5}, dot, 2.5)
	})
}

// notificationsPanel is the Notifications tool window, as IntelliJ's:
// its title, options and Hide, then the notifications, newest first.
func (a *App) notificationsPanel(c *ui.Context) {
	pal := theme.Of(c)
	nc := &a.notices
	ui.Column(c.Key("notifications-window")).Fill().Background(pal.Sidebar).Children(func() {
		ui.Row(c).FillWidth().Height(editorTabBarHeight).Padding(0, 6).Gap(toolWindowActionGap).Background(pal.TabBar).BorderWidth(0, 0, 1, 0).BorderColor(pal.Hairline).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.Notifications()).Bold().FontSize(widget.FontSize(c, 12)).Padding(0, 6).SingleLine().Shrink(0)
			ui.Box(c).Grow(1)
			toolWindowAction(c, glyph.MoreVertical, locales.NotificationsOptions(), locales.NotificationsOptions(), 0, false).Menu(func(m *ui.Menu) {
				if m.Item(locales.NotificationsClearAll()).Disabled(len(nc.list) == 0).Chosen() {
					a.clearNotifications()
				}
			})
			toolWindowAction(c, glyph.Minus, locales.NotificationsHide(), locales.NotificationsHide(), 0, false).OnClick(a.toggleNotifications)
		})
		if len(nc.list) == 0 {
			ui.Column(c).Grow(1).FillWidth().Center().Padding(16).Children(func() {
				ui.Text(c, locales.NotificationsEmpty()).TextColor(pal.Muted).TextAlign(ui.Center).MaxWidth(240)
			})
			return
		}
		ui.Scroll(c).Grow(1).FillWidth().Label(locales.Notifications()).Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				for _, n := range nc.list {
					row := ui.Column(c.Key(n)).FillWidth().Padding(8, 10).BorderWidth(0, 0, 1, 0).BorderColor(pal.Separator)
					row.Children(func() { a.notificationBody(c, n, row.Hovered()) })
				}
			})
		})
	})
}

// notificationBalloon shows the newest notification over the editors'
// bottom right corner while the Notifications tool window is hidden, as
// IntelliJ's balloons: information for a while, an error until closed.
func (a *App) notificationBalloon(c *ui.Context) {
	nc := &a.notices
	n := nc.balloon
	if n == nil || nc.open {
		return
	}
	if !n.isErr {
		now := c.Now()
		if nc.balloonUntil.IsZero() {
			nc.balloonUntil = now.Add(balloonTime)
		}
		if !now.Before(nc.balloonUntil) {
			nc.balloon = nil
			return
		}
		c.After(nc.balloonUntil.Sub(now))
	}
	pal := theme.Of(c)
	ui.Column(c.Key("notification-balloon")).Absolute().Right(stripeWidth+12).Bottom(12).Width(360).Padding(10, 12).Radius(8).
		Background(pal.Popover).Border(1, pal.PopoverEdge).Shadow(0, 5, 18, 0, theme.Shade(.24)).
		Children(func() { a.notificationBody(c, n, true) })
}

// notificationBody is a notification's icon, text, time and links, with
// its close button where hovered.
func (a *App) notificationBody(c *ui.Context, n *notification, hovered bool) {
	pal := theme.Of(c)
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
		icon, tint := glyph.Bell, pal.Muted
		if n.isErr {
			icon, tint = glyph.ErrorMark, pal.Err
		}
		ui.Icon(c, icon).Size(16, 16).Shrink(0).TextColor(tint)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(6).Children(func() {
			ui.Text(c, n.msg).FontSize(widget.FontSize(c, 13)).FillWidth().Selectable()
			if len(n.actions) == 0 {
				return
			}
			ui.Row(c).Gap(12).Wrap().Children(func() {
				for _, act := range n.actions {
					b := ui.ButtonBase(c.Key(act.label)).Label(act.label).KeepFocus()
					b.Children(func() {
						t := ui.Text(c, act.label).FontSize(widget.FontSize(c, 13)).TextColor(c.Theme().Accent).SingleLine()
						if b.Hovered() {
							t.Underline()
						}
					})
					b.OnClick(func() {
						a.dismissNotification(n)
						act.fn()
					})
				}
			})
		})
		ui.Column(c).Shrink(0).AlignItems(ui.End).Gap(4).Children(func() {
			if hovered {
				toolWindowAction(c, glyph.CloseSmall, locales.NotificationsClose(), locales.NotificationsClose(), 0, false).Height(18).MinWidth(18).OnClick(func() { a.dismissNotification(n) })
			}
			ui.Text(c, n.at.Format("15:04")).FontSize(widget.FontSize(c, 11)).TextColor(pal.Dim).SingleLine()
		})
	})
}
