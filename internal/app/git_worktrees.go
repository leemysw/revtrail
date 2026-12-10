// INPUT: 当前仓库的 git worktree 列表。
// OUTPUT: Git 工具窗口的 Worktrees 标签页（按 IntelliJ）：工作树列表与新建、打开、删除、刷新。
// POS: IntelliJ Git 工具窗口 Worktrees 标签页的对应实现。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/git"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/locales"
)

// worktreePanel is the Worktrees tab's state.
type worktreePanel struct {
	loading   bool
	loadedFor string // the repository list was read for
	list      []git.Worktree
	err       string
	selected  string // the chosen worktree's path
	seq       uint64
}

func (a *App) loadWorktrees() {
	p := &a.git.worktrees
	p.seq++
	p.loading, p.loadedFor, p.err = true, a.git.root, ""
	seq, gen, ctx, root := p.seq, a.gen, a.wsCtx, a.git.root
	go func() {
		list, err := git.Worktrees(ctx, root)
		a.post.Post(func() {
			if a.gen != gen || p.seq != seq {
				return
			}
			p.loading, p.list = false, list
			if err != nil {
				p.err = gitErrLine(err)
			}
		})
	}()
}

// worktreeLabel is a worktree's folder as the list shows it, with the
// home folder as ~.
func worktreeLabel(path string) string {
	if home, err := os.UserHomeDir(); err == nil {
		if rel, ok := strings.CutPrefix(path, home+string(filepath.Separator)); ok {
			return "~" + string(filepath.Separator) + rel
		}
	}
	return path
}

// worktreesView is the Worktrees tab: its toolbar, then each working
// tree with its branch.
func (a *App) worktreesView() {
	pal := theme.Of()
	p := &a.git.worktrees
	a.when(func() bool { return a.git.root == "" }, func() {
		logWindowHint(locales.MsgThisFolderIsNotInAGitRepository())
	}, func() {
		ui.Watch(a.flag(func() bool { return p.loadedFor != a.git.root && !p.loading }), func(load, _ bool) {
			if load {
				a.loadWorktrees()
				a.touch()
			}
		})
		sel := func() *git.Worktree {
			a.track()
			for i := range p.list {
				if p.list[i].Path == p.selected {
					return &p.list[i]
				}
			}
			return nil
		}
		ui.Row().Style(s.Height(editorTabBarHeight), s.Width(s.Fill), s.Padding(0, 6), s.Gap(toolWindowActionGap), s.Align(s.Center), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0)).Children(func() {
			toolWindowAction(glyph.Plus, locales.GitWorktreeNew(), locales.GitWorktreeNew(), 0, a.flag(func() bool { return a.git.busy })).OnClick(a.do(func() {
				a.promptNewWorktree()
			}))
			toolWindowAction(glyph.Folder, locales.GitWorktreeOpen(), locales.GitWorktreeOpen(), 0, func() bool { w := sel(); return w == nil || w.Prunable }).OnClick(a.do(func() {
				if w := sel(); w != nil && !w.Prunable {
					a.openProject(w.Path)
				}
			}))
			toolWindowAction(glyph.Delete, locales.GitDeleteAction(), locales.GitDeleteAction(), 0, func() bool { w := sel(); return w == nil || w.Main || a.git.busy }).OnClick(a.do(func() {
				if w := sel(); w != nil && !w.Main && !a.git.busy {
					a.deleteWorktree(*w)
				}
			}))
			toolWindowAction(glyph.Refresh, locales.CommitRefresh(), locales.CommitRefresh(), 0, a.flag(func() bool { return p.loading })).OnClick(a.do(func() {
				a.loadWorktrees()
			}))
		})
		on(a, func() string {
			switch {
			case p.err != "":
				return p.err
			case len(p.list) == 0:
				return locales.MsgLoading()
			}
			return ""
		}, func(hint string) {
			if hint != "" {
				logWindowHint(hint)
				return
			}
			list := func() []git.Worktree { a.track(); return p.list }
			ui.List(list, func(w git.Worktree) git.Worktree { return w }, func(w git.Worktree, _ ui.ListRow) {
				a.worktreeRow(w)
			}).Style(s.Padding(4, 4), s.Width(s.Fill), s.Grow(1)).Label(locales.GitWindowWorktrees())
		})
	})
}

// worktreeRow is a working tree of the Worktrees tab.
func (a *App) worktreeRow(w git.Worktree) {
	pal := theme.Of()
	p := &a.git.worktrees
	chosen := a.flag(func() bool { return w.Path == p.selected })
	row := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(logRowHeight), s.Padding(0, 8), s.Gap(6), s.Align(s.Center), s.Justify(s.Start), s.Radius(4),
		s.Hover(s.Background(pal.Pill)), s.When(chosen, s.Background(pal.ListSelection))).Label(w.Path)
	row.Children(func() {
		glyph.Draw(glyph.Folder, 16, pal.Muted)
		ui.Text(worktreeLabel(w.Path)).Style(s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1)).TooltipTruncated()
		branch := w.Branch
		if branch == "" {
			branch = fmt.Sprintf(locales.GitWorktreeDetached(), shortHash(w.Head))
		}
		ui.Box().Style(s.Width(4))
		glyph.Draw(glyph.Git, 16, pal.Muted)
		ui.Text(branch).Style(s.TextColor(pal.Muted), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1))
		if w.Main {
			ui.Text(locales.GitWorktreeMain()).Style(s.TextColor(pal.Dim), s.SingleLine(true), s.NoShrink(true))
		}
		if w.Prunable {
			ui.Text(locales.GitWorktreeMissing()).Style(s.TextColor(pal.Err), s.SingleLine(true), s.NoShrink(true))
		}
	})
	row.OnClick(a.do(func() { p.selected = w.Path }))
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(locales.GitWorktreeOpen()).Disabled(w.Prunable).OnClick(a.do(func() {
			a.openProject(w.Path)
		}))
		m.Item(locales.GitCopyPath()).OnClick(a.do(func() {
			a.services.WriteClipboard(w.Path)
		}))
		m.Separator()
		m.Item(locales.GitDeleteAction()).Disabled(w.Main || a.git.busy).OnClick(a.do(func() {
			a.deleteWorktree(w)
		}))
	})
}

// promptNewWorktree is IntelliJ's Create Worktree: a branch, new from
// HEAD or one that exists, checked out in a folder beside the repository.
func (a *App) promptNewWorktree() {
	ctx, root := a.wsCtx, a.git.root
	a.ask(&gitPrompt{
		title: locales.GitWorktreeNew(), detail: fmt.Sprintf(locales.GitWorktreeDetail(), worktreeLabel(filepath.Dir(root))), placeholder: "branch-name", submitLabel: locales.MsgCreate(),
		toggleLabel: locales.GitWorktreeCreateBranch(), toggle: true,
		submit: func(branch string, create bool) {
			branch = strings.TrimSpace(branch)
			dir := filepath.Join(filepath.Dir(root), filepath.Base(root)+"-"+strings.ReplaceAll(branch, "/", "-"))
			a.runBranchJob(fmt.Sprintf(locales.GitWorktreeCreated(), worktreeLabel(dir)), func() error { return git.AddWorktree(ctx, root, dir, branch, create) })
		},
	})
}

// deleteWorktree removes a linked worktree once confirmed, and one with
// changes only once confirmed again.
func (a *App) deleteWorktree(w git.Worktree) {
	ctx, root := a.wsCtx, a.git.root
	label := worktreeLabel(w.Path)
	var remove func(force bool)
	remove = func(force bool) {
		a.startGitJob(gitJob{
			done: fmt.Sprintf(locales.GitWorktreeDeleted(), label),
			run:  func() error { return git.RemoveWorktree(ctx, root, w.Path, force) },
			handled: func(err error) bool {
				if force || !strings.Contains(err.Error(), "modified or untracked") {
					return false
				}
				a.actionConfirm = &confirmation{title: locales.GitWorktreeDelete(), message: fmt.Sprintf(locales.GitWorktreeDirty(), label), actions: []action{
					{locales.GitForceDelete(), func() { a.actionConfirm = nil; remove(true) }},
					{locales.Cancel(), func() { a.actionConfirm = nil }},
				}}
				return true
			},
		})
	}
	a.actionConfirm = &confirmation{title: locales.GitWorktreeDelete(), message: fmt.Sprintf(locales.GitWorktreeDeleteQ(), label), detail: locales.GitWorktreeDeleteDetail(), actions: []action{
		{locales.GitDeleteAction(), func() { a.actionConfirm = nil; remove(false) }},
		{locales.Cancel(), func() { a.actionConfirm = nil }},
	}}
}
