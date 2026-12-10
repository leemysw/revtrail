// INPUT: 提交信息编辑器、commitai 与最近提交信息。
// OUTPUT: 生成 / 历史提交信息等操作。
// POS: Commit 工具窗口的提交信息区。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/locales"
)

func (a *App) commitMessageActions(included func() int) {
	history := locales.CommitMessageHistory()
	toggle := a.do(func() {
		if !a.git.busy {
			a.git.messageHistoryOpen = !a.git.messageHistoryOpen
		}
	})
	b := toolWindowAction(glyph.CommitHistory, history, history+" (Ctrl+M)", 0, a.flag(func() bool { return a.git.busy })).OnClick(toggle)
	ui.Shortcut(ui.Ctrl, ui.KeyM, toggle)
	open := bind(a, &a.git.messageHistoryOpen, nil)
	ui.PopoverBase(b, open, func(panel ui.Element) {
		pal := theme.Of()
		panel.Style(s.Width(300), s.Padding(4), s.Background(pal.Popover), s.Radius(6), s.BorderWidth(1), s.BorderColor(pal.PopoverEdge))
		ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(260)).Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				a.live(func() {
					if len(a.git.messageHistory) == 0 {
						ui.Text(locales.CommitHistoryEmpty()).Style(s.Padding(7), s.TextColor(pal.Muted))
					}
					for _, msg := range a.git.messageHistory {
						title, _, _ := strings.Cut(msg, "\n")
						row := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(5, 8), s.Radius(4), s.Hover(s.Background(pal.Pill))).Label(title).Tooltip(msg)
						row.Children(func() { ui.Text(title).Style(s.SingleLine(true), s.Ellipsis("…")) })
						row.OnClick(a.do(func() { a.git.message = msg; a.git.messageHistoryOpen = false }))
					}
				})
			})
		})
	})
	a.live(func() {
		if a.git.generatingMessage {
			ui.Spinner().Tooltip(locales.AiGenerating())
			return
		}
		title := locales.AiGenerateCommit()
		configured := a.cfg.AIBaseURL != "" && strings.TrimSpace(a.cfg.AIModel) != ""
		n := included()
		disabled := a.git.busy || configured && n == 0 && !a.git.amend
		tip := title
		if !configured {
			tip = locales.AiConfigure()
		} else if n == 0 && !a.git.amend {
			tip = locales.AiIncludeFirst()
		}
		toolWindowAction(glyph.AISparkle, title, tip, 0, disabled).OnClick(a.do(func() {
			if !configured {
				a.host.OpenSettings()
				a.settingsGo("ai")
				a.host.RefreshSettings()
				return
			}
			a.generateCommitMessage()
		}))
	})
}

func (a *App) generateCommitMessage() {
	if !a.saveNamedFiles() {
		return
	}
	changes := a.git.includedChanges()
	batches := a.commitBatches(changes)
	ctx, root, gen := a.wsCtx, a.git.root, a.gen
	base, model, language := a.cfg.AIBaseURL, strings.TrimSpace(a.cfg.AIModel), i18n.Locale()
	original, amend, head := a.git.message, a.git.amend, a.git.head
	a.git.generatingMessage, a.git.commitError = true, ""
	go func() {
		patch, err := commitDiff(ctx, batches, amend)
		if err == nil && patch == "" {
			err = errors.New(locales.AiIncludeFirst())
		}
		var message string
		if err == nil {
			client, keyErr := aiClient(base)
			err = keyErr
			if err == nil {
				message, err = client.Generate(ctx, model, language, patch)
			}
		}
		if err == nil {
			var current string
			current, err = commitDiff(ctx, batches, amend)
			if err == nil && current != patch {
				err = errors.New(locales.AiSelectionChanged())
			}
		}
		a.post.Post(func() {
			if gen != a.gen {
				return
			}
			a.git.generatingMessage = false
			if a.git.root != root || a.git.busy || a.git.message != original || !slices.Equal(changes, a.git.includedChanges()) || a.git.amend != amend || a.git.head != head {
				return
			}
			if err != nil {
				a.git.commitError = err.Error()
				return
			}
			a.git.message = message
		})
	}()
}
