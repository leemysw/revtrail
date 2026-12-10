// INPUT: 当前仓库的远端、剪贴板与当前文件。
// OUTPUT: Git 菜单新增的操作：Manage Remotes 对话框（列出、添加、编辑、移除远端）、Clone 对话框、Merge… / Rebase…、当前文件的 Add / Show Diff / Rollback、从剪贴板应用补丁。
// POS: IntelliJ Git 主菜单里没有其它入口的操作。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/git"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// remotesDialog is IntelliJ's Git Remotes dialog for the current
// repository. Its changes apply at once, as IntelliJ's do.
type remotesDialog struct {
	root     string
	list     []git.Remote
	loaded   bool
	busy     bool
	err      string
	selected string // the chosen remote's name
	seq      uint64
	form     *remoteForm
}

// remoteForm is IntelliJ's Define Remote dialog, for a new remote or one
// being edited.
type remoteForm struct {
	old       string // the remote edited; "" for a new one
	name, url string
	err       string
}

func (a *App) openRemotes() {
	if a.git.root == "" {
		a.note(locales.MsgThisFolderIsNotInAGitRepository(), true)
		return
	}
	a.git.remoteDialog = &remotesDialog{root: a.git.root}
	a.loadRemotes()
}

func (a *App) loadRemotes() {
	d := a.git.remoteDialog
	d.seq++
	seq, gen, ctx, root := d.seq, a.gen, a.wsCtx, d.root
	go func() {
		list, err := git.RemoteList(ctx, root)
		a.post.Post(func() {
			if a.gen != gen || a.git.remoteDialog != d || d.seq != seq {
				return
			}
			d.list, d.loaded, d.err = list, true, ""
			if err != nil {
				d.err = gitErrLine(err)
			}
			if !slices.ContainsFunc(list, func(r git.Remote) bool { return r.Name == d.selected }) {
				d.selected = ""
				if len(list) > 0 {
					d.selected = list[0].Name
				}
			}
		})
	}()
}

// changeRemotes runs a change to the remotes off the UI thread, then
// reads them again. A failure shows in the form when one is open.
func (a *App) changeRemotes(run func(ctx context.Context, root string) error, done func()) {
	d := a.git.remoteDialog
	if d == nil || d.busy {
		return
	}
	d.busy = true
	gen, ctx, root := a.gen, a.wsCtx, d.root
	go func() {
		err := run(ctx, root)
		a.post.Post(func() {
			if a.gen != gen || a.git.remoteDialog != d {
				return
			}
			d.busy = false
			if err != nil {
				if d.form != nil {
					d.form.err = gitErrLine(err)
				} else {
					d.err = gitErrLine(err)
				}
				return
			}
			d.err = ""
			if done != nil {
				done()
			}
			a.loadRemotes()
			a.refreshGit()
		})
	}()
}

func (d *remotesDialog) chosen() *git.Remote {
	for i := range d.list {
		if d.list[i].Name == d.selected {
			return &d.list[i]
		}
	}
	return nil
}

func (a *App) remotesModal() {
	d := a.git.remoteDialog
	on(a, func() *remoteForm { return d.form }, func(f *remoteForm) {
		if f != nil {
			a.remoteFormModal(d, f)
		} else {
			a.remotesList(d)
		}
	})
}

func (a *App) remotesList(d *remotesDialog) {
	pal := theme.Of()
	dismiss := func() { a.git.remoteDialog = nil }
	edit := func(r git.Remote) { d.form = &remoteForm{old: r.Name, name: r.Name, url: r.URL} }
	detail := ""
	if len(a.git.roots) > 1 {
		detail = a.repoLabel(d.root)
	}
	a.modal(locales.GitRemotesTitle(), 560, 0, dismiss, dismiss, func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(locales.GitRemotesTitle()).Style(s.FontSize(widget.FontSize(15)), s.FontWeight(s.Bold), s.SingleLine(true))
			ui.Text(detail).Style(s.FontSize(widget.FontSize(12)), s.TextColor(pal.Muted), s.SingleLine(true), s.Shrink(1))
		})
		ui.Column().Style(s.Width(s.Fill), s.Height(220), s.BorderWidth(1), s.BorderColor(pal.Hairline), s.Radius(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Padding(0, 6), s.Gap(toolWindowActionGap), s.Align(s.Center), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				toolWindowAction(glyph.Plus, locales.GitDefineRemote(), locales.GitDefineRemote(), 0, a.flag(func() bool { return d.busy })).OnClick(a.do(func() {
					name := "origin"
					if slices.ContainsFunc(d.list, func(r git.Remote) bool { return r.Name == name }) {
						name = ""
					}
					d.form = &remoteForm{name: name}
				}))
				none := a.flag(func() bool { return d.chosen() == nil || d.busy })
				toolWindowAction(glyph.Minus, locales.GitRemoveRemote(), locales.GitRemoveRemote(), 0, none).OnClick(a.do(func() {
					if sel := d.chosen(); sel != nil && !d.busy {
						name := sel.Name
						a.changeRemotes(func(ctx context.Context, root string) error { return git.RemoveRemote(ctx, root, name) }, nil)
					}
				}))
				toolWindowAction(glyph.GitOpen, locales.GitEditRemote(), locales.GitEditRemote(), 0, none).OnClick(a.do(func() {
					if sel := d.chosen(); sel != nil && !d.busy {
						edit(*sel)
					}
				}))
			})
			ui.Row().Style(s.Width(s.Fill), s.Height(24), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0)).Children(func() {
				ui.Text(locales.GitRemoteName()).Style(s.TextColor(pal.Muted), s.Width(120), s.SingleLine(true))
				ui.Text(locales.GitRemoteURL()).Style(s.TextColor(pal.Muted), s.SingleLine(true), s.Grow(1))
			})
			on(a, func() int {
				switch {
				case !d.loaded:
					return 1
				case len(d.list) == 0 && d.err == "":
					return 2
				}
				return 0
			}, func(state int) {
				switch state {
				case 1:
					modalHint(locales.MsgLoading())
					return
				case 2:
					modalHint(locales.GitNoRemotes())
					return
				}
				rows := func() []git.Remote { a.track(); return d.list }
				ui.List(rows, func(r git.Remote) git.Remote { return r }, func(r git.Remote, _ ui.ListRow) {
					row := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(24), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.Justify(s.Start)).Label(r.Name)
					row.Style(s.When(a.flag(func() bool { return r.Name == d.selected }), s.Background(pal.ListSelection)))
					row.Children(func() {
						ui.Text(r.Name).Style(s.Width(120), s.SingleLine(true), s.Ellipsis("…"))
						ui.Text(r.URL).Style(s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.Shrink(1))
					})
					row.OnClick(a.do(func() { d.selected = r.Name }))
					row.OnPointer(func(ev ui.PointerEvent) {
						if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 && !d.busy {
							a.do(func() { edit(r) })()
						}
					})
				}).Style(s.Width(s.Fill), s.Grow(1)).Label(locales.GitRemotesTitle())
			})
		})
		a.when(func() bool { return d.err != "" }, func() {
			ui.Text(a.text(func() string { return d.err })).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(12)), s.TextColor(pal.Err))
		})
		ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Justify(s.End)).Children(func() {
			ui.PrimaryButton(locales.MsgOK()).Style(s.MinWidth(80)).OnClick(a.do(dismiss))
		})
	})
}

func (a *App) remoteFormModal(d *remotesDialog, f *remoteForm) {
	pal := theme.Of()
	title := locales.GitDefineRemote()
	if f.old != "" {
		title = locales.GitEditRemote()
	}
	ready := func() bool { return strings.TrimSpace(f.name) != "" && strings.TrimSpace(f.url) != "" && !d.busy }
	dismiss := func() { d.form = nil }
	submit := func() {
		if !ready() {
			return
		}
		old, name, url := f.old, strings.TrimSpace(f.name), strings.TrimSpace(f.url)
		a.changeRemotes(func(ctx context.Context, root string) error {
			if old == "" {
				return git.AddRemote(ctx, root, name, url)
			}
			return git.EditRemote(ctx, root, old, name, url)
		}, func() {
			d.form, d.selected = nil, name
		})
	}
	a.modal(title, 480, 0, dismiss, submit, func() {
		ui.Text(title).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(15)), s.FontWeight(s.Bold))
		field := func(label string, value *string, placeholder string) ui.Element {
			var input ui.Element
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(label).Style(s.Width(48), s.SingleLine(true))
				input = ui.TextInput(bind(a, value, nil)).Placeholder(placeholder).Style(s.Grow(1), s.Height(28)).Label(label)
			})
			return input
		}
		nameInput := field(locales.GitRemoteName()+":", &f.name, "origin")
		field(locales.GitRemoteURL()+":", &f.url, "git@github.com:owner/repo.git")
		if f.name == "" {
			nameInput.AutoFocus()
		}
		a.when(func() bool { return f.err != "" }, func() {
			ui.Text(a.text(func() string { return f.err })).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(12)), s.TextColor(pal.Err))
		})
		ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(locales.Cancel()).Style(s.MinWidth(80)).OnClick(a.do(dismiss))
			ui.PrimaryButton(locales.MsgOK()).Style(s.MinWidth(80)).Disabled(a.flag(func() bool { return !ready() })).OnClick(a.do(submit))
		})
	})
}

// cloneDialog is IntelliJ's Clone Repository dialog: a URL, and the
// folder it goes to, named after the URL until the folder is edited.
type cloneDialog struct {
	url, dir  string
	parent    string
	dirEdited bool
	busy      bool
	err       string
}

func (a *App) openClone() {
	parent := ""
	switch {
	case a.root != "":
		parent = filepath.Dir(a.root)
	case len(a.cfg.Recent) > 0:
		parent = filepath.Dir(a.cfg.Recent[0])
	default:
		parent, _ = os.UserHomeDir()
	}
	a.git.clone = &cloneDialog{parent: parent, dir: parent}
}

func (a *App) cloneModal() {
	d := a.git.clone
	pal := theme.Of()
	a.sync(func() {
		if !d.dirEdited {
			d.dir = filepath.Join(d.parent, git.CloneName(d.url))
		}
	})
	ready := func() bool { return strings.TrimSpace(d.url) != "" && strings.TrimSpace(d.dir) != "" && !d.busy }
	busy := a.flag(func() bool { return d.busy })
	dismiss := func() {
		if !d.busy {
			a.git.clone = nil
		}
	}
	submit := func() {
		if !ready() {
			return
		}
		url, dir := strings.TrimSpace(d.url), strings.TrimSpace(d.dir)
		d.busy, d.err = true, ""
		gen := a.gen
		go func() {
			err := git.Clone(context.Background(), url, dir)
			a.post.Post(func() {
				if a.gen != gen || a.git.clone != d {
					return
				}
				d.busy = false
				if err != nil {
					d.err = gitErrLine(err)
					return
				}
				a.git.clone = nil
				a.openProject(dir)
			})
		}()
	}
	a.modal(locales.GitCloneTitle(), 520, 0, dismiss, submit, func() {
		ui.Text(locales.GitCloneTitle()).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(15)), s.FontWeight(s.Bold))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(locales.GitRemoteURL()+":").Style(s.Width(64), s.SingleLine(true))
			ui.TextInput(bind(a, &d.url, nil)).Placeholder("git@github.com:owner/repo.git").Style(s.Grow(1), s.Height(28)).Label(locales.GitRemoteURL()).Disabled(busy).AutoFocus()
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(locales.GitCloneDirectory()).Style(s.Width(64), s.SingleLine(true))
			ui.TextInput(bind(a, &d.dir, func() { d.dirEdited = true })).Style(s.Grow(1), s.Height(28)).Label(locales.GitCloneDirectory()).Disabled(busy)
			ui.Button("…").Disabled(busy).OnClick(a.do(func() {
				pick, gen := a.host.PickFolder, a.gen
				go func() {
					p, err := pick(d.parent)
					a.post.Post(func() {
						if a.gen != gen || a.git.clone != d || err != nil || p == "" {
							return
						}
						d.parent, d.dirEdited = p, false
					})
				}()
			}))
		})
		ui.Text(a.text(func() string {
			if d.busy {
				return locales.GitCloning()
			}
			return d.err
		})).Style(s.Width(s.Fill), s.FontSize(widget.FontSize(12)), s.TextColor(func() s.Color {
			if d.busy {
				return pal.Muted
			}
			return pal.Err
		})).Hidden(a.flag(func() bool { return !d.busy && d.err == "" }))
		ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(func() {
			ui.Button(locales.Cancel()).Style(s.MinWidth(80)).Disabled(busy).OnClick(a.do(dismiss))
			ui.PrimaryButton(locales.GitCloneAction()).Style(s.MinWidth(80)).Disabled(a.flag(func() bool { return !ready() })).OnClick(a.do(submit))
		})
	})
}

// promptMerge is IntelliJ's Merge…: a branch or tag to merge into the
// current branch.
func (a *App) promptMerge() {
	if a.git.root == "" || a.git.branch == "" {
		return
	}
	a.ask(&gitPrompt{
		title: fmt.Sprintf(locales.GitMergeIntoTitle(), a.git.branch), placeholder: locales.GitBranchOrTag(), submitLabel: locales.GitMerge(),
		submit: func(ref string, _ bool) { a.mergeInto(ref) },
	})
}

// promptRebase is IntelliJ's Rebase…: the branch to rebase the current
// branch onto.
func (a *App) promptRebase() {
	if a.git.root == "" || a.git.branch == "" {
		return
	}
	a.ask(&gitPrompt{
		title: fmt.Sprintf(locales.GitRebaseOntoTitle(), a.git.branch), placeholder: locales.GitBranchOrTag(), submitLabel: locales.GitRebase(),
		submit: func(ref string, _ bool) { a.rebaseOnto(ref) },
	})
}

// currentFileChanges is the active file's path and its changes, for the
// Git menu's Current File items; ok is false outside a repository.
func (a *App) currentFileChanges() (path string, changes []git.Change, ok bool) {
	path = a.activePath()
	if path == "" || a.git.root == "" {
		return "", nil, false
	}
	if _, _, ok := a.repoRelativePath(path); !ok {
		return "", nil, false
	}
	return path, slices.DeleteFunc(a.changesUnder([]string{path}), func(ch git.Change) bool { return changeID(ch) != path }), true
}

// addCurrentFile is IntelliJ's Add: the active file goes under version
// control.
func (a *App) addCurrentFile() {
	path, _, ok := a.currentFileChanges()
	if !ok {
		return
	}
	root, rel, _ := a.repoRelativePath(path)
	ctx := a.wsCtx
	a.runBranchJob(fmt.Sprintf(locales.GitAddedFile(), filepath.Base(path)), func() error { return git.Add(ctx, root, rel) })
}

func (a *App) showCurrentFileDiff() {
	if _, changes, ok := a.currentFileChanges(); ok {
		if len(changes) == 0 {
			a.note(locales.GitNoFileChanges(), false)
			return
		}
		a.showGitDiff(changes[0], false)
	}
}

func (a *App) rollbackCurrentFile() {
	if _, changes, ok := a.currentFileChanges(); ok {
		if len(changes) == 0 {
			a.note(locales.GitNoFileChanges(), false)
			return
		}
		a.discardGitChanges(changes)
	}
}

func (a *App) commitCurrentFile() {
	if path, _, ok := a.currentFileChanges(); ok {
		a.commitPaths([]string{path})
	}
}

// rollbackAll is the Rollback… of Uncommitted Changes: every change but
// the ignored files.
func (a *App) rollbackAll() {
	a.discardGitChanges(slices.DeleteFunc(slices.Clone(a.git.changes), func(ch git.Change) bool { return ch.Status() == '!' }))
}

// applyClipboardPatch is IntelliJ's Apply Patch from Clipboard.
func (a *App) applyClipboardPatch() {
	if a.git.root == "" {
		return
	}
	patch := a.services.ReadClipboard()
	if !strings.Contains(patch, "diff --git") && !strings.Contains(patch, "@@ ") {
		a.note(locales.GitNoClipboardPatch(), true)
		return
	}
	ctx, root := a.wsCtx, a.git.root
	a.runBranchJob(locales.GitAppliedPatch(), func() error { return git.ApplyPatchText(ctx, root, patch) })
}
