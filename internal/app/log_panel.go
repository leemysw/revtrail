// INPUT: langserver 输出与 logs 存储。
// OUTPUT: 底部 Output 面板的日志视图。
// POS: 语言服务器与工具输出的展示。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"log"
	"log/slog"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/langserver"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// serverLog is a logger for a language server: it keeps the line in the
// app's output log and draws the window again.
func (a *App) serverLog(source string) func(string, ...any) {
	return func(format string, args ...any) {
		msg := fmt.Sprintf(format, args...)
		a.logs.Add(slog.LevelInfo, source, msg)
		log.Printf("%s: %s", source, msg)
		a.post.Post(func() {})
	}
}

// serverStateLog notes a language server's state in the output log.
func (a *App) serverStateLog(source string, state langserver.State, err error) {
	msg := ""
	level := slog.LevelInfo
	switch state {
	case langserver.Starting:
		msg = "Starting"
	case langserver.Ready:
		msg = "Ready"
	case langserver.Failed:
		level = slog.LevelError
		msg = fmt.Sprintf("Failed: %v", err)
	}
	if msg != "" {
		a.logs.Add(level, source, msg)
	}
}

// logView draws the output panel.
func (a *App) logView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(6, 12), s.Align(s.Center)).Children(func() {
			ui.Text(locales.MsgOutput()).Style(s.FontWeight(s.Bold), s.Grow(1))
			ui.Button(locales.MsgClear()).Label(locales.MsgClearOutput()).OnClick(a.do(func() {
				a.logs.Clear()
			}))
		})
		a.when(func() bool { return len(a.logs.Snapshot()) == 0 }, func() {
			ui.Text(locales.MsgNoOutputYet()).Style(s.TextColor(theme.Of().Muted), s.Padding(12))
		})
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(2, 12, 12, 12), s.Gap(3)).Children(func() {
				a.live(func() { a.logEntries() })
			})
		})
	})
}

// logEntries are the output panel's lines.
func (a *App) logEntries() {
	for _, e := range a.logs.Snapshot() {
		color := theme.Of().Muted
		if e.Level >= slog.LevelError {
			color = theme.Of().Err
		}
		ui.Text(e.At.Format("15:04:05")+"  "+strings.ToUpper(e.Level.String())+"  "+e.Source+"  "+e.Message).Style(s.FontSize(widget.FontSize(12)), s.TextColor(color))
	}
}
