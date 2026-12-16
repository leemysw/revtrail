// INPUT: 选中的文本（来自 Markdown 预览、PDF 预览、HTML 预览或代码编辑器）与现有 AI provider 配置（commitai）。
// OUTPUT: translateState、translateText、translateActiveSelection、closeTranslate 与 translateModal：利用已配置 AI provider 的流式选词翻译弹窗，支持切换目标语言、复制译文与一键存为批注。
// POS: 复用设置 › AI 模型服务的选词翻译功能。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"errors"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/commitai"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// resolveAIClient loads the saved AI provider client; tests replace it
// to point at a local httptest server without touching the OS keychain.
var resolveAIClient = aiClient

type translateState struct {
	quote        string
	contextText  string
	targetLang   string
	result       string
	loading      bool
	err          string
	unconfigured bool
	copied       bool
	savedNote    bool
	seq          uint64
	cancel       context.CancelFunc
	saveNote     func(note string)
}

func (a *App) closeTranslate() {
	if tr := a.translate; tr != nil {
		if tr.cancel != nil {
			tr.cancel()
			tr.cancel = nil
		}
		a.translate = nil
	}
}

func (a *App) translateText(quote, contextText string, saveNote func(note string)) {
	quote = strings.TrimSpace(quote)
	if quote == "" {
		a.note(locales.TranslateNoSelection(), false)
		return
	}
	a.closeTranslate()
	tr := &translateState{
		quote:       quote,
		contextText: strings.TrimSpace(contextText),
		targetLang:  commitai.DefaultTargetLanguage(quote),
		saveNote:    saveNote,
	}
	a.translate = tr
	if a.cfg.AIBaseURL == "" || strings.TrimSpace(a.cfg.AIModel) == "" {
		tr.unconfigured = true
		return
	}
	a.runTranslate(tr)
}

func (a *App) runTranslate(tr *translateState) {
	if tr == nil {
		return
	}
	if tr.cancel != nil {
		tr.cancel()
		tr.cancel = nil
	}
	if a.cfg.AIBaseURL == "" || strings.TrimSpace(a.cfg.AIModel) == "" {
		tr.unconfigured = true
		tr.loading = false
		return
	}
	tr.unconfigured = false
	tr.loading = true
	tr.result = ""
	tr.err = ""
	tr.copied = false
	tr.savedNote = false
	tr.seq++
	seq, gen := tr.seq, a.gen
	base := a.cfg.AIBaseURL
	model := strings.TrimSpace(a.cfg.AIModel)
	targetLang := tr.targetLang
	quote := tr.quote
	contextText := tr.contextText
	parent := a.wsCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	tr.cancel = cancel

	go func() {
		defer cancel()
		client, err := resolveAIClient(base)
		var out string
		if err == nil {
			out, err = client.TranslateStream(ctx, model, targetLang, quote, contextText, func(chunk string) {
				a.post.Post(func() {
					if a.gen != gen || a.translate != tr || tr.seq != seq {
						return
					}
					tr.result += chunk
				})
			})
		}
		a.post.Post(func() {
			if a.gen != gen || a.translate != tr || tr.seq != seq {
				return
			}
			tr.loading = false
			tr.cancel = nil
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return
				}
				tr.err = err.Error()
				return
			}
			tr.result = out
		})
	}()
}

// translateActiveSelection translates the currently selected text in the
// focused code editor, with surrounding lines as context.
func (a *App) translateActiveSelection() {
	if g := a.focus; g != nil {
		if d := a.docs[g.active]; d != nil && d.html != nil && d.html.web != nil && g.markdownModes[d.path] == markdownRendered {
			a.captureHTMLSelection(d, d.html, "", func(sel htmlSelection) {
				a.translateHTMLSelection(d, d.html, sel)
			})
			return
		}
	}
	st := a.activeEditor()
	if st == nil || st.Buffer == nil {
		a.note(locales.TranslateNoSelection(), false)
		return
	}
	r := st.Selection()
	if r.Anchor == r.Head {
		a.note(locales.TranslateNoSelection(), false)
		return
	}
	from, to := min(r.Anchor, r.Head), max(r.Anchor, r.Head)
	quote := st.Buffer.Slice(from, to)
	if strings.TrimSpace(quote) == "" {
		a.note(locales.TranslateNoSelection(), false)
		return
	}
	pos := st.Buffer.Pos(from)
	lineStart := max(0, pos.Line-1)
	lineEnd := min(st.Buffer.LineCount()-1, pos.Line+1)
	var ctxLines []string
	for ln := lineStart; ln <= lineEnd; ln++ {
		if t := strings.TrimSpace(st.Buffer.Line(ln)); t != "" {
			ctxLines = append(ctxLines, t)
		}
	}
	a.translateText(quote, strings.Join(ctxLines, "\n"), nil)
}

func (a *App) translateModal() {
	tr := a.translate
	if tr == nil {
		return
	}
	pal := theme.Of()
	langs := []struct {
		id    string
		label string
	}{
		{"Simplified Chinese", locales.TranslateTargetZh()},
		{"English", locales.TranslateTargetEn()},
		{"Japanese", locales.TranslateTargetJa()},
	}

	ui.Overlay(func() {
		back := ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			s.Align(s.Center), s.Justify(s.Center), s.Background(theme.Shade(.20)),
		).Modal()
		back.OverlayShortcut(0, ui.KeyEscape, a.do(a.closeTranslate))
		back.Children(func() {
			card := ui.Column().Style(
				s.Width(520), s.Padding(18), s.Gap(12), s.Radius(9),
				s.BorderWidth(1), s.BorderColor(pal.PopoverEdge), s.Background(pal.Popover),
				s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: 0, Color: theme.Shade(.32)}),
			).Role(ui.RoleDialog).Label(locales.TranslateTitle())
			card.Children(func() {
				// Header row: sparkle icon + title + target language pills + close
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
					glyph.Draw(glyph.AISparkle, 15, s.Palette.Accent)
					ui.Text(locales.TranslateTitle()).Style(s.FontSize(widget.FontSize(14)), s.FontWeight(s.Semibold), s.TextColor(pal.Text), s.SingleLine(true))
					ui.Box().Style(s.Grow(1))
					a.live(func() {
						if tr.unconfigured {
							return
						}
						ui.Row().Style(s.Gap(2), s.Align(s.Center)).Children(func() {
							for _, lang := range langs {
								l := lang
								active := tr.targetLang == l.id
								bg := s.Transparent
								fg := pal.Muted
								if active {
									bg = pal.SelectedRow
									fg = pal.Text
								}
								btn := ui.ButtonBase().Label(l.label).Style(
									s.Height(22), s.Padding(0, 7), s.Radius(4), s.Align(s.Center),
									s.Background(bg), s.Hover(s.Background(pal.Pill)),
								)
								btn.Children(func() {
									ui.Text(l.label).Style(s.FontSize(widget.FontSize(11)), s.TextColor(fg), s.SingleLine(true))
								})
								btn.OnClick(a.do(func() {
									if tr.targetLang != l.id {
										tr.targetLang = l.id
										a.runTranslate(tr)
									}
								}))
							}
						})
					})
					closeBtn := ui.ButtonBase().Label(locales.Close()).Style(
						s.Width(24), s.Height(24), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(pal.Pill)),
					)
					closeBtn.Children(func() { glyph.Draw(glyph.CloseSmall, 15, pal.Muted) })
					closeBtn.OnClick(a.do(a.closeTranslate))
				})

				// Source text preview
				ui.ScrollView().Style(
					s.Width(s.Fill), s.MaxHeight(92), s.Radius(6),
					s.Background(pal.Card), s.BorderWidth(1), s.BorderColor(pal.Separator),
				).Children(func() {
					ui.Box().Style(s.Width(s.Fill), s.Padding(8, 10)).Selectable().Children(func() {
						ui.Text(tr.quote).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(12)), s.LineHeight(1.5), s.TextColor(pal.Muted))
					})
				})

				// Translation output / unconfigured state.
				// Keep ScrollView outside the streaming a.live block so scrolling
				// is never reset while tokens stream in.
				a.when(func() bool { return tr.unconfigured }, func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(12, 4), s.Gap(10), s.Align(s.Start)).Children(func() {
						ui.Text(locales.TranslateConfigureHint()).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(13)), s.LineHeight(1.55), s.TextColor(pal.Text))
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
							ui.Button(locales.Cancel()).Style(s.Height(28), s.Radius(5)).OnClick(a.do(a.closeTranslate))
							ui.PrimaryButton(locales.TranslateOpenSettings()).Style(s.Height(28), s.Radius(5)).OnClick(a.do(func() {
								a.closeTranslate()
								a.host.OpenSettings()
								a.settingsGo("ai")
								a.host.RefreshSettings()
							}))
						})
					})
				})

				a.when(func() bool { return !tr.unconfigured }, func() {
					ui.ScrollView().Style(
						s.Width(s.Fill), s.MinHeight(72), s.MaxHeight(260), s.Radius(6),
						s.Background(pal.Editor), s.BorderWidth(1), s.BorderColor(pal.Separator),
					).Children(func() {
						a.live(func() {
							ui.Column().Style(s.Width(s.Fill), s.Padding(10, 12), s.Gap(8)).Selectable().Children(func() {
								switch {
								case tr.err != "":
									ui.Text(tr.err).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(12)), s.LineHeight(1.5), s.TextColor(pal.Err))
								case tr.result != "":
									ui.Text(tr.result).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(13.5)), s.LineHeight(1.65), s.TextColor(pal.ReaderText))
									if tr.loading {
										ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
											ui.Spinner()
											ui.Text(locales.TranslateLoading()).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted))
										})
									}
								case tr.loading:
									ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
										ui.Spinner()
										ui.Text(locales.TranslateLoading()).Style(s.FontSize(widget.FontSize(13)), s.TextColor(pal.Muted))
									})
								}
							})
						})
					})

					// Footer actions
					a.live(func() {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
							if tr.saveNote != nil && tr.result != "" && !tr.loading {
								noteLabel := locales.TranslateSaveAsNote()
								if tr.savedNote {
									noteLabel = locales.TranslateSavedNote()
								}
								ui.Button(noteLabel).Disabled(tr.savedNote).Style(s.Height(28), s.Radius(5)).OnClick(a.do(func() {
									tr.saveNote(tr.result)
									tr.savedNote = true
									a.note(locales.TranslateSavedNote(), false)
								}))
							}
							ui.Box().Style(s.Grow(1))
							ui.Button(locales.Retry()).Disabled(tr.loading).Style(s.Height(28), s.Radius(5)).OnClick(a.do(func() {
								a.runTranslate(tr)
							}))
							copyLabel := locales.TranslateCopy()
							if tr.copied {
								copyLabel = locales.TranslateCopied()
							}
							ui.PrimaryButton(copyLabel).Disabled(tr.result == "").Style(s.Height(28), s.Radius(5)).OnClick(a.do(func() {
								a.services.WriteClipboard(tr.result)
								tr.copied = true
							}))
						})
					})
				})
			})
		})
	})
}
