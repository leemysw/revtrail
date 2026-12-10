// INPUT: git 操作需要的确认与输入。
// OUTPUT: 通用模态框、gitPrompt 输入框、本地改动冲突时的 Smart / Force Checkout 选择。
// POS: Git 相关对话框的公共件；树的复制 / 移动对话框也复用 gitPrompt。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/git"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// modal draws a dialog over the dimmed window via widget.Modal.
func (a *App) modal(label string, width, height float32, dismiss, enter func(), body func()) {
	if enter != nil {
		enter = a.do(enter)
	}
	widget.Modal(label, width, height, a.do(dismiss), enter, body)
}

// modalHeader is a dialog's title line, with a Close button.
func (a *App) modalHeader(title, detail string, dismiss func()) {
	widget.ModalHeader(title, detail, locales.Close(), a.do(dismiss))
}

// modalHint fills a dialog's body with one muted line.
func modalHint(msg string) { widget.ModalHint(msg) }

// confirmAction opens a standard two-button confirmation dialog (okLabel + Cancel).
func (a *App) confirmAction(title, message, detail, okLabel string, run func()) {
	a.actionConfirm = &confirmation{
		title:   title,
		message: message,
		detail:  detail,
		actions: []action{
			{okLabel, func() { a.actionConfirm = nil; run() }},
			{locales.Cancel(), func() { a.actionConfirm = nil }},
		},
	}
}

type gitChoiceOption struct {
	value, label, desc string
}

// gitChoiceDialog asks for one of a few ways to do an operation, as
// IntelliJ's Reset and Update Project dialogs.
type gitChoiceDialog struct {
	title, subtitle, groupLabel string
	selected                    string
	options                     []gitChoiceOption
	submitLabel                 string
	submit                      func(string)
}

func (a *App) gitChoiceModal() {
	d := a.git.choice
	if d == nil {
		return
	}
	pal := theme.Of()
	dismiss := func() { a.git.choice = nil }
	submit := func() {
		a.git.choice = nil
		d.submit(d.selected)
	}
	a.modal(d.title, 480, 0, dismiss, submit, func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Text(d.title).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(15)), s.FontWeight(s.Bold))
			ui.Text(d.subtitle).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted))
		})
		ui.Text(d.groupLabel).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(12)), s.FontWeight(s.Bold), s.TextColor(pal.Muted))
		selected := bind(a, &d.selected, nil)
		ui.RadioGroup(func() {
			for _, opt := range d.options {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(2, 0)).Children(func() {
					ui.Radio(selected, opt.value, opt.label)
					if opt.desc != "" {
						ui.Text(opt.desc).Style(s.Width(s.Fill), s.Padding(0, 0, 0, 22), s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted))
					}
				})
			}
		}).Label(d.groupLabel).Style(s.Width(s.Fill), s.Gap(6))
		ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(locales.Cancel()).Style(s.MinWidth(80)).OnClick(a.do(dismiss))
			ui.PrimaryButton(d.submitLabel).Style(s.MinWidth(80)).OnClick(a.do(submit))
		})
	})
}

// gitPrompt asks for a name or a text, with an optional checkbox, as
// IntelliJ's Create New Branch dialog with its Checkout branch option.
type gitPrompt struct {
	title, detail, placeholder, submitLabel string
	value                                   string
	toggleLabel                             string
	toggle                                  bool
	optional, multiline                     bool
	submit                                  func(value string, toggle bool)
}

func (a *App) ask(p *gitPrompt) {
	if !a.git.busy {
		a.git.prompt = p
	}
}

func (a *App) gitPromptModal() {
	p := a.git.prompt
	if p == nil {
		return
	}
	width := float32(420)
	if p.multiline {
		width = 640
	}
	value := func() string {
		if p.multiline {
			return p.value
		}
		return strings.TrimSpace(p.value)
	}
	ready := func() bool { return p.optional || strings.TrimSpace(p.value) != "" }
	dismiss := func() { a.git.prompt = nil }
	submit := func() {
		if ready() {
			a.git.prompt = nil
			p.submit(value(), p.toggle)
		}
	}
	a.modal(p.title, width, 0, dismiss, nil, func() {
		ui.Text(p.title).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(15)), s.FontWeight(s.Bold))
		if p.detail != "" {
			ui.Text(p.detail).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(12)), s.TextColor(theme.Of().Muted))
		}
		text := bind(a, &p.value, nil)
		if p.multiline {
			area := ui.TextArea(text)
			area.Placeholder(p.placeholder)
			area.OnShortcut(ui.Cmd, ui.KeyEnter, a.do(submit))
			area.Style(s.Width(s.Fill), s.Height(180)).Label(p.title).AutoFocus()
		} else {
			input := ui.TextInput(text).Placeholder(p.placeholder)
			input.OnSubmit(a.do(submit))
			input.Style(s.Width(s.Fill), s.Height(28)).Label(p.title).AutoFocus()
		}
		if p.toggleLabel != "" {
			ui.Checkbox(bind(a, &p.toggle, nil), p.toggleLabel)
		}
		ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(locales.Cancel()).OnClick(a.do(dismiss))
			ui.PrimaryButton(p.submitLabel).Disabled(a.flag(func() bool { return !ready() })).OnClick(a.do(submit))
		})
	})
}

// localProblem is the text of IntelliJ's Git Checkout Problem dialog for
// one operation. force is "" when the operation offers no Force variant.
type localProblem struct {
	title, message, detail string
	smart, force, dont     string
}

func checkoutProblem() localProblem {
	return localProblem{
		title: locales.GitCheckoutProblem(), message: locales.GitCheckoutOverwrite(), detail: locales.GitSmartCheckoutDetail(),
		smart: locales.GitSmartCheckout(), force: locales.GitForceCheckout(), dont: locales.GitDontCheckout(),
	}
}

func mergeProblem() localProblem {
	return localProblem{
		title: locales.GitMergeProblem(), message: locales.GitMergeOverwrite(), detail: locales.GitSmartMergeDetail(),
		smart: locales.GitSmartMerge(), dont: locales.GitDontMerge(),
	}
}

// askLocalChanges asks what to do when git refused an operation because
// it would overwrite local changes. Smart sets them aside and brings them
// back after; Force drops them.
func (a *App) askLocalChanges(p localProblem, retry func(git.LocalChanges)) {
	choose := func(mode git.LocalChanges) func() {
		return func() { a.actionConfirm = nil; retry(mode) }
	}
	actions := []action{{p.smart, choose(git.StashChanges)}}
	if p.force != "" {
		actions = append(actions, action{p.force, choose(git.DiscardChanges)})
	}
	actions = append(actions, action{p.dont, func() { a.actionConfirm = nil }})
	a.actionConfirm = &confirmation{title: p.title, message: p.message, detail: p.detail, actions: actions}
}
