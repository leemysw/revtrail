// INPUT: internal/annotations 批注条目、internal/theme 荧光笔配色、internal/glyph 图标与 locales 文案。
// OUTPUT: Fill / Dot / ColorLabel、SelectionBar、EditorState、NoteModal、Sidebar。
// POS: Markdown 与 PDF 共用的荧光笔划线与批注 UI 组件。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package annotui

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/annotations"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// Fill returns the translucent highlighter marker background for c.
func Fill(c annotations.Color) s.Color {
	pal := theme.Of()
	switch annotations.NormalizeColor(c) {
	case annotations.Green:
		return pal.HighlightGreen
	case annotations.Blue:
		return pal.HighlightBlue
	case annotations.Pink:
		return pal.HighlightPink
	case annotations.Purple:
		return pal.HighlightPurple
	default:
		return pal.HighlightYellow
	}
}

// Dot returns the saturated accent color used for color swatches, note
// underlines, and sidebar card accents.
func Dot(c annotations.Color) s.Color {
	pal := theme.Of()
	switch annotations.NormalizeColor(c) {
	case annotations.Green:
		return pal.HighlightGreenDot
	case annotations.Blue:
		return pal.HighlightBlueDot
	case annotations.Pink:
		return pal.HighlightPinkDot
	case annotations.Purple:
		return pal.HighlightPurpleDot
	default:
		return pal.HighlightYellowDot
	}
}

// ColorLabel returns the localized name of a highlighter color.
func ColorLabel(c annotations.Color) string {
	switch annotations.NormalizeColor(c) {
	case annotations.Green:
		return locales.AnnotGreen()
	case annotations.Blue:
		return locales.AnnotBlue()
	case annotations.Pink:
		return locales.AnnotPink()
	case annotations.Purple:
		return locales.AnnotPurple()
	default:
		return locales.AnnotYellow()
	}
}

// SelectionBar renders a compact pill with five highlighter color buttons,
// an "Add Note" action, an optional AI "Translate" action, and an optional
// Copy action for the active text selection.
func SelectionBar(onColor func(annotations.Color), onNote func(), onTranslate func(), onCopy func()) {
	pal := theme.Of()
	ui.Row().Style(
		s.Padding(2, 6), s.Gap(4), s.Align(s.Center), s.Radius(6),
		s.Background(pal.Popover), s.BorderWidth(1), s.BorderColor(pal.PopoverEdge),
	).Children(func() {
		for _, color := range annotations.Colors {
			c := color
			tip := locales.AnnotHighlight() + " · " + ColorLabel(c)
			btn := ui.ButtonBase().Label(tip).Tooltip(tip).KeepFocus().Style(
				s.Width(20), s.Height(20), s.Radius(10), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(pal.Pill)), s.Pressed(s.Background(pal.Pill)),
			)
			btn.Children(func() {
				ui.Box().Style(s.Width(12), s.Height(12), s.Radius(6), s.Background(Dot(c)))
			})
			btn.OnClick(func() {
				if onColor != nil {
					onColor(c)
				}
			})
		}
		ui.Box().Style(s.Width(1), s.Height(14), s.Margin(0, 2), s.Background(pal.Separator))
		if onNote != nil {
			noteBtn := ui.ButtonBase().Label(locales.AnnotAddNote()).Tooltip(locales.AnnotAddNote()).KeepFocus().Style(
				s.Height(22), s.Padding(0, 7), s.Gap(4), s.Radius(4), s.Align(s.Center),
				s.Hover(s.Background(pal.Pill)), s.Pressed(s.Background(pal.Pill)),
			)
			noteBtn.Children(func() {
				glyph.Draw(glyph.GitOpen, 13, pal.Text)
				ui.Text(locales.AnnotAddNote()).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Text), s.SingleLine(true))
			})
			noteBtn.OnClick(onNote)
		}
		if onTranslate != nil {
			trBtn := ui.ButtonBase().Label(locales.TranslateAction()).Tooltip(locales.TranslateAction()).KeepFocus().Style(
				s.Height(22), s.Padding(0, 7), s.Gap(4), s.Radius(4), s.Align(s.Center),
				s.Hover(s.Background(pal.Pill)), s.Pressed(s.Background(pal.Pill)),
			)
			trBtn.Children(func() {
				glyph.Draw(glyph.AISparkle, 13, pal.Text)
				ui.Text(locales.TranslateAction()).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Text), s.SingleLine(true))
			})
			trBtn.OnClick(onTranslate)
		}
		if onCopy != nil {
			copyBtn := ui.ButtonBase().Label(locales.AnnotCopyQuote()).Tooltip(locales.AnnotCopyQuote()).KeepFocus().Style(
				s.Width(22), s.Height(22), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(pal.Pill)), s.Pressed(s.Background(pal.Pill)),
			)
			copyBtn.Children(func() { glyph.Draw(glyph.Copy, 13, pal.Muted) })
			copyBtn.OnClick(onCopy)
		}
	})
}

// EditorState drives NoteModal for either creating a new annotated highlight
// or editing an existing one.
type EditorState struct {
	EntryID string // empty when creating a new highlight with a note
	Quote   string
	Color   *ui.Signal[annotations.Color]
	Note    *ui.Signal[string]
}

// NewEditorState constructs an EditorState for NoteModal.
func NewEditorState(entryID, quote string, color annotations.Color, note string) *EditorState {
	return &EditorState{
		EntryID: entryID,
		Quote:   quote,
		Color:   ui.NewSignal(annotations.NormalizeColor(color)),
		Note:    ui.NewSignal(note),
	}
}

// NoteModal renders a centered modal overlay to pick a highlighter color and
// edit the note attached to a highlight.
func NoteModal(st *EditorState, onSave func(color annotations.Color, note string), onDelete func(), onCancel func()) {
	if st == nil {
		return
	}
	pal := theme.Of()
	title := locales.AnnotAddNote()
	if st.EntryID != "" {
		title = locales.AnnotEditNote()
	}
	save := func() {
		if onSave != nil {
			onSave(st.Color.Peek(), strings.TrimSpace(st.Note.Peek()))
		}
	}
	cancel := func() {
		if onCancel != nil {
			onCancel()
		}
	}
	ui.Overlay(func() {
		back := ui.Box().Style(
			s.Position(s.Absolute), s.Left(0), s.Top(0), s.Right(0), s.Bottom(0),
			s.Align(s.Center), s.Justify(s.Center), s.Background(theme.Shade(.20)),
		).Modal()
		back.OverlayShortcut(0, ui.KeyEscape, cancel)
		back.Children(func() {
			card := ui.Column().Style(
				s.Width(440), s.Padding(18), s.Gap(14), s.Radius(9),
				s.BorderWidth(1), s.BorderColor(pal.PopoverEdge), s.Background(pal.Popover),
				s.Shadow(s.BoxShadow{X: 0, Y: 10, Blur: 28, Spread: 0, Color: theme.Shade(.32)}),
			).Role(ui.RoleDialog).Label(title)
			card.Children(func() {
				// Header
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
					ui.Text(title).Style(s.FontSize(widget.FontSize(14)), s.FontWeight(s.Semibold), s.TextColor(pal.Text))
					ui.Box().Style(s.Grow(1))
					closeBtn := ui.ButtonBase().Label(locales.Close()).Style(
						s.Width(24), s.Height(24), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(pal.Pill)),
					)
					closeBtn.Children(func() { glyph.Draw(glyph.CloseSmall, 15, pal.Muted) })
					closeBtn.OnClick(cancel)
				})
				// Quote preview with dynamic left accent bar
				quote := strings.TrimSpace(st.Quote)
				if quote != "" {
					ui.Row().Style(
						s.Width(s.Fill), s.Align(s.Stretch), s.Radius(6), s.Overflow(s.Clip),
						s.Background(pal.Card), s.BorderWidth(1), s.BorderColor(pal.Separator),
					).Children(func() {
						ui.Box().Style(
							s.Width(3), s.NoShrink(true),
							s.Dynamic(func() s.Attr { return s.Background(Dot(st.Color.Get())) }),
						)
						ui.Text(excerpt(quote, 220)).Style(
							s.Grow(1), s.Shrink(1), s.Padding(8, 10),
							s.FontSize(widget.FontSize(12)), s.LineHeight(1.5), s.TextColor(pal.ReaderText),
						)
					})
				}
				// Highlighter color picker
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					for _, color := range annotations.Colors {
						c := color
						label := ColorLabel(c)
						btn := ui.ButtonBase().Label(label).Tooltip(label).Style(
							s.Width(26), s.Height(26), s.Radius(13), s.Align(s.Center), s.Justify(s.Center),
							s.Dynamic(func() s.Attr {
								if st.Color.Get() == c {
									return s.Of(s.BorderWidth(2), s.BorderColor(Dot(c)), s.Background(Fill(c)))
								}
								return s.Hover(s.Background(pal.Pill))
							}),
						)
						btn.Children(func() {
							ui.Box().Style(s.Width(14), s.Height(14), s.Radius(7), s.Background(Dot(c)))
						})
						btn.OnClick(func() { st.Color.Set(c) })
					}
				})
				// Multi-line note input
				area := ui.TextArea(st.Note).Lines(3, 7).Placeholder(locales.AnnotNotePlaceholder()).OnSubmit(save)
				area.Label(locales.AnnotAddNote()).AutoFocus().Style(s.Width(s.Fill), s.FontSize(widget.FontSize(13)), s.LineHeight(1.5))
				// Actions row
				ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
					if st.EntryID != "" && onDelete != nil {
						del := ui.Button(locales.AnnotDelete()).Style(s.Height(28), s.Radius(5), s.TextColor(pal.Err))
						del.OnClick(onDelete)
					}
					ui.Box().Style(s.Grow(1))
					ui.Button(locales.Cancel()).Style(s.Height(28), s.Radius(5), s.MinWidth(72)).OnClick(cancel)
					ui.PrimaryButton(locales.MsgSave()).Style(s.Height(28), s.Radius(5), s.MinWidth(72)).OnClick(save)
				})
			})
		})
	})
}

// Sidebar renders the collapsible right-hand list of highlights and notes
// with color filtering, click-to-jump, and quick edit/delete actions.
func Sidebar(
	entries []annotations.Entry,
	filter *ui.Signal[annotations.Color],
	focusedID string,
	onJump func(annotations.Entry),
	onEdit func(annotations.Entry),
	onDelete func(annotations.Entry),
	onClose func(),
) {
	pal := theme.Of()
	ui.Column().Style(
		s.Width(288), s.Height(s.Fill), s.NoShrink(true),
		s.Background(pal.Sidebar), s.BorderColor(pal.Separator), s.BorderWidth(0, 0, 0, 1),
	).Children(func() {
		// Sidebar header
		ui.Row().Style(
			s.Width(s.Fill), s.Height(34), s.Padding(0, 8, 0, 12), s.Gap(6), s.Align(s.Center),
			s.BorderColor(pal.Separator), s.BorderWidth(0, 0, 1, 0),
		).Children(func() {
			ui.Text(locales.AnnotTitle()).Style(s.FontSize(widget.FontSize(12)), s.FontWeight(s.Semibold), s.TextColor(pal.Text), s.SingleLine(true))
			if len(entries) > 0 {
				ui.Box().Style(s.Padding(1, 6), s.Radius(8), s.Background(pal.Pill)).Children(func() {
					ui.Text(fmt.Sprint(len(entries))).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted), s.SingleLine(true))
				})
			}
			ui.Box().Style(s.Grow(1))
			if onClose != nil {
				btn := ui.ButtonBase().Label(locales.Close()).Tooltip(locales.Close()).Style(
					s.Width(22), s.Height(22), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
					s.Hover(s.Background(pal.Pill)),
				)
				btn.Children(func() { glyph.Draw(glyph.CloseSmall, 14, pal.Muted) })
				btn.OnClick(onClose)
			}
		})
		// Color filter bar
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(6, 10), s.Gap(4), s.Align(s.Center),
			s.BorderColor(pal.Separator), s.BorderWidth(0, 0, 1, 0),
		).Children(func() {
			allBtn := ui.ButtonBase().Label(locales.AnnotAll()).Style(
				s.Height(22), s.Padding(0, 7), s.Radius(4), s.Align(s.Center),
				s.Dynamic(func() s.Attr {
					if filter.Get() == "" {
						return s.Background(pal.SelectedRow)
					}
					return s.Hover(s.Background(pal.Pill))
				}),
			)
			allBtn.Children(func() {
				ui.Text(locales.AnnotAll()).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Text), s.SingleLine(true))
			})
			allBtn.OnClick(func() { filter.Set("") })
			for _, color := range annotations.Colors {
				c := color
				label := ColorLabel(c)
				sw := ui.ButtonBase().Label(label).Tooltip(label).Style(
					s.Width(22), s.Height(22), s.Radius(11), s.Align(s.Center), s.Justify(s.Center),
					s.Dynamic(func() s.Attr {
						if filter.Get() == c {
							return s.Of(s.BorderWidth(1.5), s.BorderColor(pal.PopoverEdge), s.Background(pal.SelectedRow))
						}
						return s.Hover(s.Background(pal.Pill))
					}),
				)
				sw.Children(func() {
					ui.Box().Style(s.Width(9), s.Height(9), s.Radius(4.5), s.Background(Dot(c)))
				})
				sw.OnClick(func() {
					if filter.Peek() == c {
						filter.Set("")
					} else {
						filter.Set(c)
					}
				})
			}
		})
		// Scrollable list of annotations
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(filter.Get, func(activeColor annotations.Color) {
				var shown []annotations.Entry
				for _, e := range entries {
					if activeColor == "" || e.Color == activeColor {
						shown = append(shown, e)
					}
				}
				if len(shown) == 0 {
					ui.Column().Style(s.Width(s.Fill), s.Padding(28, 18), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(locales.AnnotEmpty()).Style(s.FontSize(widget.FontSize(12)), s.LineHeight(1.55), s.TextColor(pal.Muted))
					})
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.Padding(10), s.Gap(8)).Children(func() {
					for _, item := range shown {
						e := item
						active := focusedID != "" && focusedID == e.ID
						bg := pal.Card
						border := pal.Separator
						if active {
							bg = pal.SelectedRow
							border = pal.PopoverEdge
						}
						card := ui.Row().Key(e.ID).Style(
							s.Width(s.Fill), s.Align(s.Stretch), s.Radius(6), s.Overflow(s.Clip),
							s.Background(bg), s.BorderWidth(1), s.BorderColor(border),
							s.Hover(s.Background(pal.SelectedRow)), s.Cursor(s.CursorPointer),
						)
						card.OnClick(func() {
							if onJump != nil {
								onJump(e)
							}
						})
						card.Children(func() {
							ui.Box().Style(s.Width(3), s.NoShrink(true), s.Background(Dot(e.Color)))
							ui.Column().Style(s.Grow(1), s.Shrink(1), s.MinWidth(0), s.Padding(8, 10), s.Gap(6)).Children(func() {
								// Meta & quick actions
								ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
									meta := locationLabel(e)
									if meta != "" {
										ui.Text(meta).Style(s.FontSize(widget.FontSize(10)), s.FontWeight(s.Medium), s.TextColor(pal.Muted), s.SingleLine(true))
									}
									ui.Box().Style(s.Grow(1))
									if onEdit != nil {
										editBtn := ui.ButtonBase().Label(locales.AnnotEditNote()).Tooltip(locales.AnnotEditNote()).Style(
											s.Width(20), s.Height(20), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
											s.Hover(s.Background(pal.Pill)),
										)
										editBtn.Children(func() { glyph.Draw(glyph.GitOpen, 12, pal.Muted) })
										editBtn.OnClick(func() { onEdit(e) })
									}
									if onDelete != nil {
										delBtn := ui.ButtonBase().Label(locales.AnnotDelete()).Tooltip(locales.AnnotDelete()).Style(
											s.Width(20), s.Height(20), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
											s.Hover(s.Background(pal.Pill)),
										)
										delBtn.Children(func() { glyph.Draw(glyph.Delete, 12, pal.Muted) })
										delBtn.OnClick(func() { onDelete(e) })
									}
								})
								// Highlighted quote excerpt with a soft matching tint
								if q := strings.TrimSpace(e.Quote); q != "" {
									ui.Box().Style(s.Width(s.Fill), s.Padding(4, 7), s.Radius(4), s.Background(Fill(e.Color).Alpha(0.55))).Children(func() {
										ui.Text(excerpt(q, 140)).Style(s.FontSize(widget.FontSize(12)), s.LineHeight(1.48), s.TextColor(pal.Text))
									})
								}
								// Optional user note
								if n := strings.TrimSpace(e.Note); n != "" {
									ui.Box().Style(s.Width(s.Fill), s.Padding(5, 8), s.Radius(4), s.Background(pal.Pill)).Children(func() {
										ui.Text(n).Style(s.FontSize(widget.FontSize(12)), s.LineHeight(1.5), s.TextColor(pal.Text))
									})
								}
							})
						})
					}
				})
			})
		})
	})
}

func locationLabel(e annotations.Entry) string {
	if e.Kind == annotations.KindPDF {
		return locales.PdfPageLabel(strconv.Itoa(e.Page + 1))
	}
	if !e.CreatedAt.IsZero() {
		return e.CreatedAt.Local().Format("01-02 15:04")
	}
	return ""
}

func excerpt(s string, maxRunes int) string {
	s = strings.Join(strings.Fields(s), " ")
	rs := []rune(s)
	if len(rs) <= maxRunes {
		return s
	}
	return string(rs[:maxRunes-1]) + "…"
}
