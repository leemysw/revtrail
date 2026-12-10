// INPUT: avatar 包与提交作者邮箱。
// OUTPUT: 作者头像的异步加载、缓存与绘制。
// POS: Git 日志、提交详情里的头像来源。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/avatar"
	"revtrail/internal/git"
	"revtrail/internal/theme"
)

// Authors' pictures, read off the UI thread once per address and kept in a
// bounded LRU cache; initials show until one comes, and where there is none.

const (
	avatarCacheLimit    = 256
	avatarRetryCooldown = time.Minute
)

type avatarEntry struct {
	bitmap    *ui.Bitmap
	loading   bool
	permanent bool // ErrNone: no picture exists, do not keep retrying
	failedAt  time.Time
	used      uint64
}

var (
	avatarClient = &http.Client{Timeout: 15 * time.Second}
	avatarSlots  = make(chan struct{}, 4) // downloads at a time
)

// avatarFetch is avatar.Fetch in the app; tests take the network away.
var avatarFetch = avatar.Fetch

func (a *App) evictOldestAvatar() {
	var oldestKey string
	var oldestUsed uint64
	first := true
	for k, v := range a.avatars {
		if v.loading {
			continue
		}
		if first || v.used < oldestUsed {
			oldestKey, oldestUsed, first = k, v.used, false
		}
	}
	if !first {
		delete(a.avatars, oldestKey)
	}
}

// avatarOf is the picture of email, or nil while it is read or when
// there is none.
func (a *App) avatarOf(email string) *ui.Bitmap {
	key := strings.ToLower(strings.TrimSpace(email))
	if key == "" {
		return nil
	}
	if a.avatars == nil {
		a.avatars = map[string]*avatarEntry{}
	}
	a.avatarClock++
	if e := a.avatars[key]; e != nil {
		e.used = a.avatarClock
		if e.bitmap != nil || e.loading || e.permanent || time.Since(e.failedAt) < avatarRetryCooldown {
			return e.bitmap
		}
		// Retry after a transient network error cooled down.
		e.loading = true
		e.failedAt = time.Time{}
		a.fetchAvatar(e, key)
		return nil
	}
	if len(a.avatars) >= avatarCacheLimit {
		a.evictOldestAvatar()
	}
	e := &avatarEntry{loading: true, used: a.avatarClock}
	a.avatars[key] = e
	a.fetchAvatar(e, key)
	return nil
}

func (a *App) fetchAvatar(e *avatarEntry, key string) {
	urls := avatar.URLs(key, hostName(a.git.web) == "GitHub", 128)
	go func() {
		avatarSlots <- struct{}{}
		defer func() { <-avatarSlots }()
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		data, err := avatarFetch(ctx, avatarClient, avatar.CacheDir(), urls)
		var bmp *ui.Bitmap
		if err == nil {
			bmp, _ = ui.DecodeBitmap(data)
		}
		permanent := errors.Is(err, avatar.ErrNone)
		failed := err != nil && !permanent
		a.post.Post(func() {
			e.loading, e.bitmap = false, bmp
			if permanent {
				e.permanent = true
			} else if failed {
				e.failedAt = time.Now()
			}
		})
	}()
}

// personAvatar is the picture of someone, size DIPs across, as Peek's:
// the picture cut to a circle, else the initials Avatar draws for its
// own size, scaled to this one.
func (a *App) personAvatar(name, email string, size float32) ui.Element {
	c := ui.Current()
	box := ui.Box().Key("avatar:"+email).Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size/2), s.Overflow(s.Clip)).Role(ui.RoleImage).Label(name)
	return box.Children(func() {
		on(a, func() *ui.Bitmap { return a.avatarOf(email) }, func(bm *ui.Bitmap) {
			if bm != nil {
				ui.Image(bm).Fit(ui.Cover).Style(s.Width(size), s.Height(size))
				return
			}
			own := ui.Untrack(c.Theme).FontSize * 2.25
			k, off := size/own, (size-own)/2
			ui.Avatar(name, nil).Style(s.Position(s.Absolute), s.Left(off), s.Top(off), s.Scale(k))
		})
	})
}

// personLine is someone of a commit in its tab: their picture, their
// name with their part where they are not the author, and under it detail.
func (a *App) personLine(p git.Person, role, detail string) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
		a.personAvatar(p.Name, p.Email, 24)
		ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(p.Name).Style(s.FontWeight(s.Bold), s.SingleLine(true))
				if role != "" {
					ui.Text(role).Style(s.TextColor(theme.Of().Muted), s.Background(theme.Of().Pill), s.Padding(0, 5), s.Radius(4), s.SingleLine(true))
				} else {
					ui.Text(p.Email).Style(s.TextColor(theme.Of().Muted), s.SingleLine(true), s.Shrink(1))
				}
			})
			ui.Text(detail).Style(s.TextColor(theme.Of().Muted), s.SingleLine(true))
		})
	})
}
