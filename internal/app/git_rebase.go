// INPUT: git.RebasePlan 与提交列表。
// OUTPUT: 交互式变基对话框、Drop / Reword / Fixup 操作。
// POS: 日志里改写历史的界面层。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/git"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// rebaseDialog is IntelliJ's Rebasing Commits dialog: the commits from
// one on, oldest first, each with what the rebase does with it.
type rebaseDialog struct {
	from, label string
	steps       []git.RebaseStep
	sel         int
	loading     bool
	err         string
}

var rebaseActions = []git.RebaseAction{git.RebasePick, git.RebaseEdit, git.RebaseReword, git.RebaseSquash, git.RebaseFixup, git.RebaseDrop}

func rebaseActionLabel(act git.RebaseAction) string {
	switch act {
	case git.RebaseEdit:
		return locales.GitActionEdit()
	case git.RebaseReword:
		return locales.GitActionReword()
	case git.RebaseSquash:
		return locales.GitActionSquash()
	case git.RebaseFixup:
		return locales.GitActionFixup()
	case git.RebaseDrop:
		return locales.GitActionDrop()
	}
	return locales.GitActionPick()
}

// loadRebasePlan reads the commits from cm to HEAD and gives them to use
// on the UI thread.
func (a *App) loadRebasePlan(cm git.Commit, use func([]git.RebaseStep)) {
	gen, ctx, root := a.gen, a.wsCtx, a.git.root
	go func() {
		steps, err := git.RebasePlan(ctx, root, cm.Hash)
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			if err != nil {
				a.notify(locales.MsgGit()+gitErrLine(err), true)
				return
			}
			use(steps)
		})
	}()
}

func (a *App) openInteractiveRebase(cm git.Commit) {
	d := &rebaseDialog{from: cm.Hash, label: cm.Short, loading: true}
	a.git.rebase = d
	a.loadRebasePlan(cm, func(steps []git.RebaseStep) {
		if a.git.rebase == d {
			d.loading, d.steps = false, git.Autosquash(steps)
		}
	})
}

func (a *App) runRebase(from, done string, steps []git.RebaseStep) {
	ctx, root := a.wsCtx, a.git.root
	a.runBranchJob(done, func() error { return git.InteractiveRebase(ctx, root, from, steps, git.StashChanges) })
}

// dropCommit is IntelliJ's Drop Commit: a rebase that leaves it out.
func (a *App) dropCommit(cm git.Commit) {
	a.actionConfirm = &confirmation{
		message: fmt.Sprintf(locales.GitDropCommitQ(), cm.Short, a.git.branch), detail: locales.GitDropCommitDetail(),
		actions: []action{
			{locales.GitDropCommit(), func() {
				a.actionConfirm = nil
				a.loadRebasePlan(cm, func(steps []git.RebaseStep) {
					steps[0].Action = git.RebaseDrop
					a.runRebase(cm.Hash, fmt.Sprintf(locales.GitDroppedCommit(), cm.Short), steps)
				})
			}},
			{locales.Cancel(), func() { a.actionConfirm = nil }},
		},
	}
}

// editCommitMessage is IntelliJ's Edit Commit Message, which warns when
// the commit is already pushed.
func (a *App) editCommitMessage(cm git.Commit) {
	gen, ctx, root := a.gen, a.wsCtx, a.git.root
	go func() {
		message, err := git.CommitMessage(ctx, root, cm.Hash)
		pushed := err == nil && git.Pushed(ctx, root, cm.Hash)
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			if err != nil {
				a.notify(locales.MsgGit()+gitErrLine(err), true)
				return
			}
			p := &gitPrompt{
				title: locales.GitEditMessageTitle(), detail: cm.Short + " · " + cm.Subject, value: message,
				submitLabel: locales.MsgSave(), multiline: true,
				submit: func(msg string, _ bool) {
					a.runBranchJob(fmt.Sprintf(locales.GitReworded(), cm.Short), func() error { return git.Reword(ctx, root, cm.Hash, msg) })
				},
			}
			if pushed {
				p.detail += "\n" + locales.GitEditMessagePushed()
			}
			a.ask(p)
		})
	}()
}

// fixupCommit starts IntelliJ's Fixup or Squash Into: a commit of the
// chosen changes whose message names cm, for a rebase to fold in.
func (a *App) fixupCommit(cm git.Commit, prefix string) {
	a.git.message = prefix + cm.Subject
	a.git.amend = false
	a.showCommitNavigator()
}

func (a *App) rebaseModal() {
	d := a.git.rebase
	if d == nil {
		return
	}
	dismiss := func() { a.git.rebase = nil }
	squashFirst := func() bool {
		return len(d.steps) > 0 && (d.steps[0].Action == git.RebaseSquash || d.steps[0].Action == git.RebaseFixup)
	}
	start := func() {
		if d.loading || d.err != "" || len(d.steps) == 0 || squashFirst() {
			return
		}
		a.git.rebase = nil
		a.runRebase(d.from, fmt.Sprintf(locales.GitRebaseDone(), a.git.branch), d.steps)
	}
	move := func(by int) {
		if j := d.sel + by; j >= 0 && j < len(d.steps) {
			d.steps[d.sel], d.steps[j] = d.steps[j], d.steps[d.sel]
			d.sel = j
		}
	}
	a.modal(locales.GitRebaseTitle(), 720, 480, dismiss, nil, func() {
		a.modalHeader(locales.GitRebaseTitle(), fmt.Sprintf(locales.GitRebaseDetail(), d.label), dismiss)
		on(a, func() string {
			switch {
			case d.loading:
				return locales.MsgLoading()
			case d.err != "":
				return d.err
			case len(d.steps) == 0:
				return locales.MsgNoCommits()
			}
			return ""
		}, func(msg string) {
			if msg != "" {
				modalHint(msg)
				return
			}
			a.rebaseSteps(d, move)
		})
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			a.when(squashFirst, func() {
				ui.Text(locales.GitRebaseFirstSquash()).Style(style.TextColor(a.edTheme.Deleted), style.FontSize(widget.FontSize(11)))
			})
			ui.Box().Style(style.Grow(1))
			ui.Button(locales.Cancel()).OnClick(a.do(dismiss))
			ui.PrimaryButton(locales.GitRebaseStart()).Disabled(a.flag(func() bool { return squashFirst() || a.git.busy })).OnClick(a.do(start))
		})
	})
}

// rebaseStepRow is a commit of the rebase as the list shows it.
type rebaseStepRow struct {
	i      int
	hash   string
	action git.RebaseAction
}

// rebaseSteps are the rebase's commits, with what to do with the chosen
// one over them and its message, while it is reworded, under them.
func (a *App) rebaseSteps(d *rebaseDialog, move func(int)) {
	pal := theme.Of()
	d.sel = min(d.sel, len(d.steps)-1)
	ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
		for _, act := range rebaseActions {
			chosen := a.flag(func() bool { return d.sel < len(d.steps) && d.steps[d.sel].Action == act })
			ui.Button(rebaseActionLabel(act)).Style(style.When(chosen, style.Background(pal.ListSelection))).OnClick(a.do(func() { d.steps[d.sel].Action = act }))
		}
		ui.Box().Style(style.Grow(1))
		ui.Button(locales.GitMoveUp()).Disabled(a.flag(func() bool { return d.sel == 0 })).OnClick(a.do(func() { move(-1) }))
		ui.Button(locales.GitMoveDown()).Disabled(a.flag(func() bool { return d.sel == len(d.steps)-1 })).OnClick(a.do(func() { move(1) }))
	})
	ui.Column().Style(style.Grow(1), style.Width(style.Fill), style.MinHeight(0), style.BorderWidth(1), style.BorderColor(pal.Hairline), style.Radius(5), style.Overflow(style.Clip)).Children(func() {
		rows := func() []rebaseStepRow {
			a.track()
			out := make([]rebaseStepRow, len(d.steps))
			for i, st := range d.steps {
				out[i] = rebaseStepRow{i, st.Commit.Hash, st.Action}
			}
			return out
		}
		ui.List(rows, func(r rebaseStepRow) rebaseStepRow { return r }, func(r rebaseStepRow, _ ui.ListRow) {
			st := d.steps[r.i]
			chosen := a.flag(func() bool { return r.i == d.sel })
			row := ui.Row().Style(style.Width(style.Fill), style.Padding(5, 8), style.Gap(10), style.Align(style.Center), style.When(chosen, style.Background(pal.ListSelection))).Label(st.Commit.Subject)
			row.OnClick(a.do(func() { d.sel = r.i }))
			row.Children(func() {
				label := ui.Text(rebaseActionLabel(st.Action)).Style(style.Width(90), style.SingleLine(true), style.FontWeight(style.Bold))
				subject := ui.Text(a.text(func() string {
					if r.i < len(d.steps) {
						return firstLine(d.steps[r.i].Message)
					}
					return ""
				})).Style(style.SingleLine(true), style.Grow(1), style.Shrink(1))
				switch st.Action {
				case git.RebaseDrop:
					label.Style(style.TextColor(a.edTheme.Deleted))
					subject.Style(style.TextColor(pal.Muted))
				case git.RebasePick:
					label.Style(style.TextColor(pal.Muted))
				}
				ui.Text(st.Commit.Short).Style(style.SingleLine(true), style.TextColor(pal.Muted), style.FontSize(widget.FontSize(11)))
			})
		}).Style(style.Grow(1), style.Width(style.Fill))
	})
	on(a, func() *git.RebaseStep {
		if d.sel >= 0 && d.sel < len(d.steps) && d.steps[d.sel].Action == git.RebaseReword {
			return &d.steps[d.sel]
		}
		return nil
	}, func(st *git.RebaseStep) {
		if st != nil {
			ui.TextArea(bind(a, &st.Message, nil)).Style(style.Width(style.Fill), style.Height(110)).Label(locales.GitActionReword())
		}
	})
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	return line
}
