// INPUT: git.PushPlan 与多仓库。
// OUTPUT: Push 对话框：仓库行、目标分支编辑、待推提交与文件 diff。
// POS: IntelliJ Push 对话框的对应实现。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/git"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

const pushPage = 100

type pushRepository struct {
	git.PushPlan
	checked, folded, pushed bool
	limit                   int
	err                     string
}
type pushWindow struct {
	repos                      []*pushRepository
	repo                       *pushRepository
	commit                     git.Commit
	detail                     *commitView
	diff                       *editor.DiffState
	file                       string
	loading, busy, hooks, tags bool
	tagMode                    string
	edit                       *pushRepository
	remote, target, url        string
	err                        string
	split, detailSplit         float32
	hideDetails, editAll       bool
	folders                    map[string]bool
}

func (a *App) reviewPush() { a.openPush("") }

func (a *App) openPush(preselect string) { a.openBranchPush(preselect, "") }

// openBranchPush opens the push window for preselect, with branch pushed
// from it: the current branch when "", as IntelliJ's Push… on a branch
// that is not checked out.
func (a *App) openBranchPush(preselect, branch string) {
	if a.git.push != nil || a.git.root == "" || a.git.busy {
		return
	}
	w := &pushWindow{loading: true, hooks: true, tagMode: "all", split: 56, detailSplit: 67, folders: map[string]bool{}}
	a.git.push = w
	ctx, dir := a.wsCtx, a.root
	go func() {
		roots := git.Roots(ctx, dir)
		var repos []*pushRepository
		for _, r := range roots {
			b := ""
			if r == preselect {
				b = branch
			}
			p, err := git.ReadPushPlan(ctx, r, b, "", "", pushPage)
			row := &pushRepository{PushPlan: p, limit: pushPage}
			if err != nil {
				row.err = gitErrLine(err)
			}
			row.checked = err == nil && p.Head != "" && (preselect == "" || r == preselect) && (len(p.Commits) > 0 || p.Expected == "")
			repos = append(repos, row)
		}
		a.post.Post(func() {
			if a.git.push != w {
				return
			}
			w.repos, w.loading = repos, false
			a.git.roots = roots
			for _, r := range repos {
				if r.checked && len(r.Commits) > 0 {
					a.selectPushCommit(w, r, r.Commits[0])
					break
				}
			}
		})
	}()
}

func (a *App) selectPushCommit(w *pushWindow, r *pushRepository, cm git.Commit) {
	w.repo, w.commit, w.diff, w.file = r, cm, nil, ""
	w.folders = map[string]bool{}
	w.detail = a.readCommitViewAt(r.Root, cm)
}

func (a *App) editPushTarget(w *pushWindow, r *pushRepository) {
	w.editAll = false
	w.edit, w.remote, w.target, w.url, w.err = r, r.Remote, r.Target, "", ""
	if w.remote == "" {
		w.remote = "origin"
	}
}

func (a *App) reloadPushRow(w *pushWindow, r *pushRepository, remote, target, url string) {
	w.busy = true
	ctx, root, branch, limit := a.wsCtx, r.Root, r.Branch, r.limit
	go func() {
		var err error
		if url != "" {
			err = git.AddBranchRemote(ctx, root, target, remote, url)
		}
		var p git.PushPlan
		if err == nil {
			p, err = git.ReadPushPlan(ctx, root, branch, remote, target, limit)
		}
		a.post.Post(func() {
			if a.git.push != w {
				return
			}
			w.busy = false
			if err != nil {
				w.err = gitErrLine(err)
				return
			}
			r.PushPlan = p
			r.err = ""
			r.checked = p.Head != "" && (len(p.Commits) > 0 || p.Expected == "")
			w.edit, w.err = nil, ""
			if len(p.Commits) > 0 {
				a.selectPushCommit(w, r, p.Commits[0])
			} else {
				w.repo, w.detail, w.diff = r, nil, nil
			}
		})
	}()
}

func (w *pushWindow) ready() bool {
	any := false
	for _, r := range w.repos {
		if r.checked {
			if r.Remote == "" || r.err != "" || r.Head == "" {
				return false
			}
			any = true
		}
	}
	return any && !w.loading && !w.busy && w.edit == nil && !w.editAll
}

func (a *App) submitPush(w *pushWindow, force bool) {
	if !w.ready() || a.git.busy {
		return
	}
	var rows []*pushRepository
	for _, r := range w.repos {
		if r.checked {
			rows = append(rows, r)
		}
	}
	ctx, hooks, tags := a.wsCtx, w.hooks, ""
	if w.tags {
		tags = w.tagMode
	}
	w.busy, a.git.busy = true, true
	w.err = ""
	go func() {
		var failures []string
		var done []*pushRepository
		for _, r := range rows {
			if ctx.Err() != nil {
				break
			}
			if err := r.Push(ctx, tags, hooks, force); err != nil {
				failures = append(failures, filepath.Base(r.Root)+": "+gitErrLine(err))
			} else {
				done = append(done, r)
			}
		}
		a.post.Post(func() {
			if a.git.push != w {
				return
			}
			for _, r := range done {
				r.checked, r.pushed = false, true
			}
			w.busy, a.git.busy = false, false
			if len(failures) == 0 {
				a.git.push = nil
				a.notify(fmt.Sprintf(locales.PushComplete(), len(done)), false)
			} else {
				w.err = strings.Join(failures, "\n")
			}
			a.refreshGit()
		})
	}()
}

func (a *App) pushPanel(w *pushWindow) {
	size := ui.Current().Size()
	pal := theme.Of()
	busy := a.flag(func() bool { return w.busy })
	ui.Overlay(func() {
		back := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(0), s.Bottom(0), s.Align(s.Center), s.Justify(s.Center), s.Background(theme.Shade(.16))).Modal()
		close := func() {
			if w.busy || a.actionConfirm != nil {
				return
			}
			if w.edit != nil || w.editAll {
				w.editAll = false
				w.edit = nil
				w.err = ""
			} else if w.diff != nil {
				w.diff = nil
				w.file = ""
			} else {
				a.git.push = nil
			}
		}
		back.OverlayShortcut(0, ui.KeyEscape, a.do(close))
		back.Children(func() {
			ui.Column().Style(s.Width(func() float32 { return min(880, size.Get().Width-24) }), s.Height(func() float32 { return min(560, size.Get().Height-32) }), s.Radius(9), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(pal.PopoverEdge), s.Background(pal.Toolbar), s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 26, Spread: 0, Color: theme.Shade(.30)})).Label(locales.PushReview()).Children(func() {
				ui.Text(locales.PushReview()).Style(s.FontWeight(s.Bold), s.Padding(9, 14))
				widget.SplitPanes(ui.SplitPercent, bind(a, &w.split, nil), func() {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
						ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Padding(4)).Children(func() {
								a.live(func() {
									if w.loading {
										ui.Text(locales.MsgLoading())
									} else if len(w.repos) == 0 {
										ui.Text(locales.MsgThisFolderIsNotInAGitRepository())
									}
									for _, r := range w.repos {
										a.pushRepoRow(w, r)
									}
								})
							})
						})
						a.when(func() bool { return len(w.repos) > 1 }, func() {
							ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Padding(2, 6), s.Justify(s.End)).Children(func() {
								ui.ButtonBase().Label(locales.PushEditAll()).Disabled(busy).OnClick(a.do(func() { w.edit = nil; w.editAll = true; w.target = ""; w.err = "" })).Children(func() { ui.Text(locales.PushEditAll()).Style(s.TextColor(s.Palette.Accent)) })
							})
						})
					})
				}, func() { a.pushDetails(w) }).Style(s.Grow(1), s.Width(s.Fill))
				on(a, func() any {
					if w.editAll {
						return true
					}
					return w.edit
				}, func(editing any) {
					switch {
					case editing == true:
						a.pushAllTargetsEditor(w)
					case w.edit != nil:
						a.pushTargetEditor(w)
					}
				})
				a.when(func() bool { return w.err != "" }, func() {
					errText := a.text(func() string { return w.err })
					ui.Text(errText).Style(s.Width(s.Fill), s.MaxLines(3), s.TextColor(pal.Err), s.Padding(4, 10)).TooltipTruncated()
				})
				ui.Row().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(6), s.Align(s.Center), s.BorderColor(pal.Separator), s.BorderWidth(1, 0, 0, 0)).Children(func() {
					ui.Checkbox(bind(a, &w.tags, nil), locales.PushTags()).Disabled(busy)
					mode := a.text(func() string {
						if w.tagMode == "follow" {
							return locales.PushTagsReachable() + " ▾"
						}
						return locales.PushTagsAll() + " ▾"
					})
					ui.Button(mode).Disabled(a.flag(func() bool { return !w.tags || w.busy })).Menu(func(m *ui.Menu) {
						m.Item(locales.PushTagsAll()).OnClick(a.do(func() {
							w.tagMode = "all"
						}))
						m.Item(locales.PushTagsReachable()).OnClick(a.do(func() {
							w.tagMode = "follow"
						}))
					})
					ui.Checkbox(bind(a, &w.hooks, nil), locales.PushHooks()).Disabled(busy)
					ui.Box().Style(s.Grow(1))
					ui.Button(locales.Cancel()).Disabled(busy).OnClick(a.do(func() { a.git.push = nil }))
					blocked := a.flag(func() bool { return !w.ready() || a.git.busy })
					ui.PrimaryButton(locales.CommitPushButton()).Disabled(blocked).OnClick(a.do(func() { a.submitPush(w, false) }))
					ui.Button("▾").Label(locales.ForcePush()).Disabled(blocked).Menu(func(m *ui.Menu) {
						m.Item(locales.ForcePush()).OnClick(a.do(func() {
							a.actionConfirm = &confirmation{message: locales.ForcePushQuestion(), actions: []action{{locales.ForcePush(), func() { a.actionConfirm = nil; a.submitPush(w, true) }}, {locales.Cancel(), func() { a.actionConfirm = nil }}}}
						}))
					})
				})
			})
		})
	})
}

func (a *App) pushRepoRow(w *pushWindow, r *pushRepository) {
	pal := theme.Of()
	name := a.repoLabel(r.Root)
	eligible := r.err == "" && r.Head != "" && !r.pushed
	ui.Row().Style(s.Width(s.Fill), s.Height(26), s.Gap(5), s.Align(s.Center)).Children(func() {
		if len(r.Commits) > 0 {
			b := ui.ButtonBase().Style(s.Width(13), s.Height(22), s.Align(s.Center), s.Justify(s.Center)).Label(name + " ▸")
			b.Children(func() {
				i := glyph.Draw(glyph.Chevron, 9, pal.Muted)
				if !r.folded {
					i.Style(s.Rotate(90))
				}
			})
			b.OnClick(a.do(func() { r.folded = !r.folded }))
		} else {
			ui.Box().Style(s.Width(13))
		}
		ui.Checkbox(bind(a, &r.checked, nil), "").Label(locales.PushInclude() + " " + name).Disabled(!eligible || w.busy)
		tint := pal.Text
		if !eligible || len(r.Commits) == 0 && !r.checked {
			tint = pal.Muted
		}
		b := ui.ButtonBase().Style(s.Width(112), s.MinWidth(24), s.Shrink(1), s.Justify(s.Start)).Label(name)
		b.Children(func() {
			ui.Text(name).Style(s.TextColor(tint), s.SingleLine(true), s.Ellipsis("…")).TooltipTruncated()
		})
		b.OnClick(a.do(func() {
			w.repo = r
			w.detail = nil
			w.diff = nil
			if len(r.Commits) > 0 {
				a.selectPushCommit(w, r, r.Commits[0])
			}
		}))
		if r.err != "" {
			ui.Text(r.err).Style(s.SingleLine(true), s.Ellipsis("…"), s.TextColor(pal.Muted)).TooltipTruncated()
			return
		}
		ui.Text(r.Branch+" →").Style(s.TextColor(tint), s.SingleLine(true))
		label := r.Remote + " : " + r.Target
		if r.Remote == "" {
			label = locales.DefineRemote()
		}
		t := ui.ButtonBase().Style(s.Shrink(1)).Label(name + " → " + label).Disabled(!eligible || w.busy)
		t.Children(func() { ui.Text(label).Style(s.SingleLine(true), s.Ellipsis("…"), s.TextColor(s.Palette.Accent)) })
		t.OnClick(a.do(func() { a.editPushTarget(w, r) }))
		status := ""
		switch {
		case r.pushed:
			status = locales.PushFinished()
		case r.Head == "":
			status = locales.PushNoCommits()
		case r.Behind:
			status = locales.PushBehind()
		case r.Remote != "" && r.Expected == "":
			status = locales.PushNewBranch()
		case len(r.Commits) == 0:
			status = locales.PushUpToDate()
		}
		if status != "" {
			ui.Text(status).Style(s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1), s.TextColor(pal.Muted)).TooltipTruncated()
		}
	})
	if r.folded {
		return
	}
	for _, cm := range r.Commits {
		b := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(21), s.Padding(0, 5, 0, 38), s.Justify(s.Start), s.Radius(3), s.Hover(s.Background(pal.Pill))).Label(cm.Subject).TooltipTruncated()
		if w.repo == r && w.commit.Hash == cm.Hash && w.detail != nil {
			b.Style(s.Background(pal.ListSelection))
		}
		b.Children(func() { ui.Text(cm.Subject).Style(s.SingleLine(true), s.Ellipsis("…")) })
		b.OnClick(a.do(func() { a.selectPushCommit(w, r, cm) }))
	}
	if r.More && !r.pushed {
		ui.Button(locales.PushShowMore()).Disabled(w.busy).OnClick(a.do(func() { r.limit += pushPage; a.reloadPushRow(w, r, r.Remote, r.Target, "") }))
	}
}

func (a *App) pushTargetEditor(w *pushWindow) {
	r := w.edit
	ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.Text(a.repoLabel(r.Root)).Style(s.FontWeight(s.Bold))
		if len(r.Remotes) == 0 {
			ui.TextInput(bind(a, &w.remote, nil)).Style(s.Width(75)).Label(locales.PushRemote())
			ui.TextInput(bind(a, &w.url, nil)).Placeholder(locales.PushRemoteURL()).Label(locales.PushRemoteURL()).Style(s.Grow(1))
		} else {
			ui.Button(a.text(func() string { return w.remote + " ▾" })).Menu(func(m *ui.Menu) {
				for _, n := range r.Remotes {
					m.Item(n).Checked(n == w.remote).OnClick(a.do(func() {
						w.remote = n
					}))
				}
			})
		}
		ui.TextInput(bind(a, &w.target, nil)).Placeholder(locales.PushTarget()).Style(s.Grow(1)).Label(locales.PushTarget()).AutoFocus()
		ui.Button(locales.Cancel()).Disabled(a.flag(func() bool { return w.busy })).OnClick(a.do(func() { w.edit = nil; w.err = "" }))
		ui.Button(locales.PushApply()).Disabled(a.flag(func() bool {
			return w.busy || strings.TrimSpace(w.target) == "" || w.remote == "" || len(r.Remotes) == 0 && strings.TrimSpace(w.url) == ""
		})).OnClick(a.do(func() { a.reloadPushRow(w, r, w.remote, strings.TrimSpace(w.target), strings.TrimSpace(w.url)) }))
	})
}

// pushDetailsState is what the Push dialog's right side shows.
type pushDetailsState struct {
	detail *commitView
	diff   *editor.DiffState
	hint   string
	hide   bool
}

func (a *App) pushDetails(w *pushWindow) {
	pal := theme.Of()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		on(a, func() pushDetailsState {
			v := w.detail
			st := pushDetailsState{detail: v, diff: w.diff, hide: w.hideDetails}
			switch {
			case v == nil:
				st.hint = locales.GitWindowSelect()
			case v.loading:
				st.hint = locales.MsgLoading()
			case v.err != "":
				st.hint = v.err
			}
			return st
		}, func(st pushDetailsState) {
			v := st.detail
			if st.hint != "" {
				logWindowHint(st.hint)
				return
			}
			if st.diff != nil {
				ui.Button("‹ " + w.file).Label(locales.GitWindowDetails()).OnClick(a.do(func() { w.diff = nil; w.file = "" }))
				editor.DiffView(st.diff).Style(s.Grow(1), s.Width(s.Fill))
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Height(28), s.Padding(0, 5), s.Align(s.Center)).Children(func() {
				toolWindowAction(glyph.CommitView, locales.GitWindowDetails(), locales.GitWindowDetails(), 0, false).OnClick(a.do(func() { w.hideDetails = !w.hideDetails }))
				ui.Box().Style(s.Grow(1))
				toolWindowAction(glyph.ExpandChanges, locales.CommitExpandAll(), locales.CommitExpandAll(), 0, false).OnClick(a.do(func() { clear(w.folders) }))
				toolWindowAction(glyph.CollapseChanges, locales.CommitCollapseAll(), locales.CommitCollapseAll(), 0, false).OnClick(a.do(func() {
					for _, f := range v.details.Files {
						if name, _, has := strings.Cut(f.Path, "/"); has {
							w.folders[name] = true
						}
					}
				}))
			})
			files := func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(6)).Children(func() {
						ui.Text(a.repoLabel(w.repo.Root)+"   "+locales.MsgDFileS(len(v.details.Files))).Style(s.FontWeight(s.Bold), s.Padding(3))
						a.live(func() { a.pushFiles(w, v) })
					})
				})
			}
			details := func() {
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(10), s.Gap(6), s.BorderColor(pal.Separator), s.BorderWidth(1, 0, 0, 0)).Children(func() {
						ui.Text(v.details.Body).Selectable()
						ui.Textf("%s · %s <%s> · %s", v.commit.Short, v.commit.Author, v.commit.Email, v.commit.Date.Format("2006-01-02 15:04")).Style(s.TextColor(pal.Muted)).Selectable()
					})
				})
			}
			if st.hide {
				files()
			} else {
				widget.SplitPanes(ui.SplitVerticalPercent, bind(a, &w.detailSplit, nil), files, details).Style(s.Width(s.Fill), s.Grow(1))
			}
		})
	})
}

// pushFiles are the files of the commit the Push dialog shows, in
// their folders.
func (a *App) pushFiles(w *pushWindow, v *commitView) {
	pal := theme.Of()
	seen := map[string]bool{}
	for _, f := range v.details.Files {
		parts := strings.Split(f.Path, "/")
		hidden := false
		for i, n := range parts[:len(parts)-1] {
			dir := strings.Join(parts[:i+1], "/")
			if !seen[dir] {
				seen[dir] = true
				b := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(22), s.Padding(0, 4, 0, float32(10+i*13)), s.Gap(5), s.Align(s.Center), s.Justify(s.Start)).Label(dir)
				b.Children(func() {
					ic := glyph.Draw(glyph.Chevron, 9, pal.Muted)
					if !w.folders[dir] {
						ic.Style(s.Rotate(90))
					}
					glyph.Draw(glyph.WelcomeFolder, 13, pal.Muted)
					ui.Text(n)
				})
				b.OnClick(a.do(func() { w.folders[dir] = !w.folders[dir] }))
			}
			if w.folders[dir] {
				hidden = true
				break
			}
		}
		if hidden {
			continue
		}
		b := ui.ButtonBase().Style(s.Width(s.Fill), s.Height(22), s.Padding(0, 4, 0, float32(18+(len(parts)-1)*13)), s.Gap(5), s.Align(s.Center), s.Justify(s.Start)).Label(f.Path)
		b.Children(func() {
			glyph.File(filepath.Base(f.Path), 14)
			ui.Text(filepath.Base(f.Path)).Style(s.SingleLine(true), s.Ellipsis("…"))
		})
		b.OnClick(a.do(func() { a.pushFileDiff(w, f) }))
	}
}
func (a *App) pushFileDiff(w *pushWindow, f git.FileStat) {
	ctx, r, cm := a.wsCtx, w.repo, w.commit
	w.file = f.Path
	go func() {
		raw, err := git.CommitFileDiff(ctx, r.Root, cm.Hash, f)
		patches, parseErr := editor.ParsePatch(string(raw))
		a.post.Post(func() {
			if a.git.push != w || w.repo != r || w.commit.Hash != cm.Hash || w.file != f.Path {
				return
			}
			if err != nil {
				w.err = gitErrLine(err)
				return
			}
			if parseErr != nil || len(patches) == 0 || patches[0].Binary {
				w.err = locales.MsgNoTextDiffAvailableFor() + f.Path
				return
			}
			w.diff = a.newGitDiffTab(patches[0], f.Path, false).state
		})
	}()
}

func (a *App) pushAllTargetsEditor(w *pushWindow) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(locales.PushAllTargets())
		ui.TextInput(bind(a, &w.target, nil)).Style(s.Grow(1)).Label(locales.PushTarget()).AutoFocus()
		ui.Button(locales.Cancel()).Disabled(a.flag(func() bool { return w.busy })).OnClick(a.do(func() { w.editAll = false; w.err = "" }))
		ui.Button(locales.PushApply()).Disabled(a.flag(func() bool { return w.busy || strings.TrimSpace(w.target) == "" })).OnClick(a.do(func() {
			ctx, target := a.wsCtx, strings.TrimSpace(w.target)
			w.busy = true
			go func() {
				plans := map[*pushRepository]git.PushPlan{}
				var fail string
				for _, r := range w.repos {
					if r.Head == "" || r.Remote == "" || r.pushed {
						continue
					}
					p, err := git.ReadPushPlan(ctx, r.Root, r.Branch, r.Remote, target, r.limit)
					if err != nil {
						fail = filepath.Base(r.Root) + ": " + gitErrLine(err)
						break
					}
					plans[r] = p
				}
				a.post.Post(func() {
					if a.git.push != w {
						return
					}
					w.busy = false
					w.err = fail
					if fail != "" {
						return
					}
					for r, p := range plans {
						r.PushPlan = p
						r.err = ""
					}
					w.editAll = false
					w.detail, w.diff = nil, nil
					if r := w.repo; r != nil && len(r.Commits) > 0 {
						a.selectPushCommit(w, r, r.Commits[0])
					}
				})
			}()
		}))
	})
}
