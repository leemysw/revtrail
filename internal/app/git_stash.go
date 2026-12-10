// INPUT: git 储藏列表。
// OUTPUT: Stash Changes、Unstash 窗口、Commit 工具窗口的 Stash 标签页（储藏与其文件、查看差异）与储藏操作（应用、弹出、删除、建分支）。
// POS: 储藏的界面层。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/git"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// stashWindow is IntelliJ's Unstash Changes dialog.
type stashWindow struct {
	open     bool
	loading  bool
	entries  []git.StashEntry
	selected int
	preview  string
	index    bool // Reinstate index
	err      string
	seq      uint64
}

func (a *App) promptStashChanges() {
	ctx, root := a.wsCtx, a.git.root
	a.ask(&gitPrompt{
		title:       locales.GitStashTitle(),
		detail:      locales.GitStashDetail(),
		placeholder: locales.GitStashMessagePlaceholder(),
		submitLabel: locales.GitStashAction(),
		toggleLabel: locales.GitIncludeUntracked(),
		optional:    true,
		submit: func(msg string, untracked bool) {
			a.runBranchJob(locales.GitStashed(), func() error { return git.StashSave(ctx, root, msg, untracked, false) })
		},
	})
}

func (a *App) openStashesModal() {
	a.git.stashes = stashWindow{open: true, seq: a.git.stashes.seq}
	a.loadStashes()
}

// loadStashes reads the list and the selected entry's diff.
func (a *App) loadStashes() {
	s := &a.git.stashes
	s.seq++
	s.loading, s.err = true, ""
	seq, gen, ctx, root, want := s.seq, a.gen, a.wsCtx, a.git.root, s.selected
	go func() {
		entries, err := git.Stashes(ctx, root)
		want = min(want, max(0, len(entries)-1))
		preview := ""
		if err == nil && len(entries) > 0 {
			preview, _ = git.StashShow(ctx, root, entries[want].Ref)
		}
		a.post.Post(func() {
			if a.gen != gen || s.seq != seq {
				return
			}
			s.loading = false
			s.entries, s.selected, s.preview = entries, want, preview
			if err != nil {
				s.err = gitErrLine(err)
			}
		})
	}()
}

func (a *App) selectStash(i int) {
	s := &a.git.stashes
	s.selected = i
	a.loadStashes()
}

func (a *App) stashesModal() {
	s := &a.git.stashes
	if !s.open {
		return
	}
	pal := theme.Of()
	busy := a.flag(func() bool { return a.git.busy })
	dismiss := func() { s.open = false }
	// ref is the selected stash's.
	ref := func() string {
		if s.selected < len(s.entries) {
			return s.entries[s.selected].Ref
		}
		return ""
	}
	a.modal(locales.GitUnstashChanges(), 720, 440, dismiss, nil, func() {
		ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(8)).Children(func() {
			ui.Text(locales.GitStashes()).Style(style.FontSize(widget.FontSize(15)), style.FontWeight(style.Bold))
			ui.Box().Style(style.Grow(1))
			ui.Button(locales.GitStashChanges()).Disabled(busy).OnClick(a.do(func() {
				dismiss()
				a.promptStashChanges()
			}))
			ui.Button(locales.Close()).OnClick(a.do(dismiss))
		})
		on(a, func() string {
			switch {
			case s.loading && len(s.entries) == 0:
				return "loading"
			case s.err != "":
				return "error"
			case len(s.entries) == 0:
				return "empty"
			}
			return ""
		}, func(state string) {
			switch state {
			case "loading":
				modalHint(locales.MsgLoading())
				return
			case "error":
				modalHint(s.err)
				return
			case "empty":
				modalHint(locales.GitNoStashes())
				return
			}
			ui.Row().Style(style.Align(style.Stretch), style.Grow(1), style.Width(style.Fill), style.Gap(10), style.MinHeight(0)).Children(func() {
				ui.Column().Style(style.Width(260), style.Height(style.Fill), style.BorderWidth(1), style.BorderColor(pal.Hairline), style.Radius(5), style.Overflow(style.Clip)).Children(func() {
					entries := func() []git.StashEntry { a.track(); return s.entries }
					key := func(st git.StashEntry) string { return st.Hash + "\x00" + st.Ref }
					ui.List(entries, key, func(st git.StashEntry, _ ui.ListRow) {
						selected := a.flag(func() bool { return s.selected < len(s.entries) && s.entries[s.selected].Hash == st.Hash })
						row := ui.Column().Style(style.Width(style.Fill), style.Padding(6, 8), style.Gap(2), style.When(selected, style.Background(pal.ListSelection))).Label(st.Message)
						row.OnClick(a.do(func() {
							if i := slices.IndexFunc(s.entries, func(e git.StashEntry) bool { return e.Hash == st.Hash }); i >= 0 {
								a.selectStash(i)
							}
						}))
						row.Children(func() {
							title := st.Message
							if title == "" {
								title = st.Ref
							}
							ui.Text(title).Style(style.SingleLine(true), style.FontSize(widget.FontSize(12)), style.FontWeight(style.Bold))
							meta := st.Ref
							if st.Branch != "" {
								meta += " · " + st.Branch
							}
							ui.Text(meta+" · "+shortDate(st.Date, time.Now())).Style(style.SingleLine(true), style.FontSize(widget.FontSize(11)), style.TextColor(pal.Muted))
						})
					}).Style(style.Grow(1), style.Width(style.Fill))
				})
				// The preview scrolls back to the top for another stash.
				on(a, ref, func(string) {
					ui.ScrollView().Style(style.Grow(1), style.Height(style.Fill), style.MinWidth(0), style.BorderWidth(1), style.BorderColor(pal.Hairline), style.Radius(5), style.Padding(8)).Children(func() {
						ui.Text(a.text(func() string {
							if strings.TrimSpace(s.preview) == "" {
								return locales.GitNoDiffPreview()
							}
							return s.preview
						})).Style(style.FontSize(widget.FontSize(11)))
					})
				})
			})
			ui.Row().Style(style.Width(style.Fill), style.Align(style.Center), style.Gap(6)).Children(func() {
				ui.Button(locales.GitDrop()).Disabled(busy).OnClick(a.do(func() { a.dropStash(ref(), a.loadStashes) }))
				ui.Button(locales.GitClearAll()).Disabled(busy).OnClick(a.do(func() { a.clearStashes(len(s.entries)) }))
				ui.Box().Style(style.Grow(1))
				ui.Checkbox(bind(a, &s.index, nil), locales.GitReinstateIndex())
				ui.Button(locales.BranchNew()).Disabled(busy).OnClick(a.do(func() {
					r := ref()
					dismiss()
					a.unstashAsBranch(r)
				}))
				ui.Button(locales.GitApply()).Disabled(busy).OnClick(a.do(func() {
					r := ref()
					dismiss()
					a.applyStash(r, false, s.index)
				}))
				ui.PrimaryButton(locales.GitPop()).Disabled(busy).OnClick(a.do(func() {
					r := ref()
					dismiss()
					a.applyStash(r, true, s.index)
				}))
			})
		})
	})
}

func (a *App) applyStash(ref string, pop, index bool) {
	ctx, root := a.wsCtx, a.git.root
	done := fmt.Sprintf(locales.GitAppliedStash(), ref)
	if pop {
		done = fmt.Sprintf(locales.GitPoppedStash(), ref)
	}
	a.runBranchJob(done, func() error { return git.StashApply(ctx, root, ref, pop, index) })
}

// dropStash drops ref once confirmed, then runs after.
func (a *App) dropStash(ref string, after func()) {
	ctx, root := a.wsCtx, a.git.root
	a.confirmStash(fmt.Sprintf(locales.GitDropStash(), ref), locales.GitDrop(), func() {
		a.startGitJob(gitJob{done: fmt.Sprintf(locales.GitDroppedStash(), ref), run: func() error { return git.StashDrop(ctx, root, ref) }, after: after})
	})
}

func (a *App) clearStashes(n int) {
	ctx, root := a.wsCtx, a.git.root
	a.confirmStash(fmt.Sprintf(locales.GitClearStashes(), n), locales.GitClearAll(), func() {
		a.git.stashes.open = false
		a.runBranchJob(locales.GitClearedStashes(), func() error { return git.StashClear(ctx, root) })
	})
}

func (a *App) unstashAsBranch(ref string) {
	ctx, root := a.wsCtx, a.git.root
	a.ask(&gitPrompt{
		title: locales.GitUnstashAsBranch(), detail: fmt.Sprintf(locales.GitFromRef(), ref), placeholder: "branch-name", submitLabel: locales.GitCreateBranch(),
		submit: func(name string, _ bool) {
			a.runBranchJob(fmt.Sprintf(locales.GitCreatedBranchFrom(), name, ref), func() error { return git.StashBranch(ctx, root, name, ref) })
		},
	})
}

// confirmStash asks over the stashes, which stay open behind.
func (a *App) confirmStash(message, label string, run func()) {
	a.confirmAction("", message, "", label, run)
}

// stashPanel is the Commit tool window's Stash tab, as IntelliJ's: the
// stashes, each opening onto the files it holds.
type stashPanel struct {
	loading   bool
	loadedFor string // the repository listed; "" to list again
	seq       uint64
	entries   []git.StashEntry
	err       string
	open      map[string]bool // stash hashes shown open
	files     map[string]stashFiles
	selected  string // a stash's hash, or stashFileKey of one of its files
}

type stashFiles struct {
	changed, untracked []git.FileStat
	err                string
}

func stashFileKey(hash, path string) string { return hash + "\x00" + path }

func (a *App) loadStashPanel() {
	s := &a.git.stash
	s.seq++
	s.loading, s.loadedFor = true, a.git.root
	seq, gen, ctx, root := s.seq, a.gen, a.wsCtx, a.git.root
	go func() {
		entries, err := git.Stashes(ctx, root)
		a.post.Post(func() {
			if a.gen != gen || s.seq != seq {
				return
			}
			s.loading, s.entries, s.err = false, entries, ""
			s.files = nil // a dropped or popped stash leaves no files behind
			if err != nil {
				s.err = gitErrLine(err)
			}
		})
	}()
}

func (a *App) toggleStash(hash string) {
	s := &a.git.stash
	if s.open == nil {
		s.open = map[string]bool{}
	}
	s.open[hash] = !s.open[hash]
	if !s.open[hash] {
		return
	}
	if _, ok := s.files[hash]; ok {
		return
	}
	gen, ctx, root := a.gen, a.wsCtx, a.git.root
	go func() {
		changed, untracked, err := git.StashFiles(ctx, root, hash)
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			if s.files == nil {
				s.files = map[string]stashFiles{}
			}
			f := stashFiles{changed: changed, untracked: untracked}
			if err != nil {
				f.err = gitErrLine(err)
			}
			s.files[hash] = f
		})
	}()
}

// selectedStash is the stash of the selected row, and the file when the
// row is a file's.
func (a *App) selectedStash() (*git.StashEntry, *git.FileStat, bool) {
	s := &a.git.stash
	hash, path, isFile := strings.Cut(s.selected, "\x00")
	for i := range s.entries {
		if s.entries[i].Hash != hash {
			continue
		}
		if !isFile {
			return &s.entries[i], nil, false
		}
		f := s.files[hash]
		for j := range f.changed {
			if f.changed[j].Path == path {
				return &s.entries[i], &f.changed[j], false
			}
		}
		for j := range f.untracked {
			if f.untracked[j].Path == path {
				return &s.entries[i], &f.untracked[j], true
			}
		}
	}
	return nil, nil, false
}

// openStashFile shows a stashed file's diff against the commit the stash
// was made on; an untracked file's against nothing.
func (a *App) openStashFile(st git.StashEntry, f git.FileStat, untracked bool) {
	cm := git.Commit{Hash: st.Hash, Short: st.Ref}
	if untracked {
		cm.Hash += "^3"
	}
	a.openCommitFile(a.git.root, a.focus, cm, f)
}

// stashView is the Stash tab: its toolbar, then the stashes.
func (a *App) stashView() {
	s := &a.git.stash
	a.sync(func() {
		if s.loadedFor != a.git.root && !s.loading {
			a.loadStashPanel()
		}
	})
	pal := theme.Of()
	ui.ScrollView().Style(style.Direction(style.Horizontal), style.Overflow(style.ScrollX), style.Width(style.Fill), style.Height(editorTabBarHeight), style.BorderColor(pal.Hairline), style.Padding(0, sidebarInset), style.Gap(toolWindowActionGap), style.Align(style.Center), style.BorderWidth(0, 0, 1, 0)).Children(func() {
		a.live(func() {
			st, file, untracked := a.selectedStash()
			toolWindowAction(glyph.Refresh, locales.GitRefreshStashes(), locales.GitRefreshStashes(), 0, s.loading).OnClick(a.do(func() {
				a.loadStashPanel()
			}))
			toolWindowAction(glyph.ShowDiff, locales.CommitShowDiff(), locales.CommitShowDiff(), 0, file == nil).OnClick(a.do(func() {
				a.openStashFile(*st, *file, untracked)
			}))
			ui.Box().Style(style.Width(1), style.Height(14), style.Background(pal.Separator))
			toolWindowAction(glyph.Unstash, locales.GitApply(), locales.GitApply(), 0, st == nil || a.git.busy).OnClick(a.do(func() {
				a.applyStash(st.Ref, false, false)
			}))
			toolWindowAction(glyph.Minus, locales.GitDrop(), locales.GitDrop(), 0, st == nil || a.git.busy).OnClick(a.do(func() {
				a.dropStash(st.Ref, nil)
			}))
		})
	})
	on(a, func() string {
		switch {
		case s.err != "":
			return "error"
		case len(s.entries) == 0 && s.loading:
			return "loading"
		case len(s.entries) == 0:
			return "empty"
		}
		return ""
	}, func(state string) {
		hint := func(text func() string) {
			ui.Text(a.text(text)).Style(style.TextColor(pal.Muted), style.Padding(12, 10))
		}
		switch state {
		case "error":
			hint(func() string { return s.err })
			return
		case "loading":
			hint(locales.MsgLoading)
			return
		case "empty":
			hint(locales.GitNoStashes)
			return
		}
		ui.ScrollView().Style(style.Grow(1), style.Width(style.Fill)).Children(func() {
			ui.Column().Style(style.Width(style.Fill), style.Padding(4, 0, 6, 0)).Children(func() {
				a.live(func() {
					for _, entry := range s.entries {
						a.stashRow(entry)
						if !s.open[entry.Hash] {
							continue
						}
						f, ok := s.files[entry.Hash]
						switch {
						case !ok:
							ui.Text(locales.MsgLoading()).Style(style.TextColor(pal.Dim), style.Padding(2, 8, 2, sidebarInset+32))
						case f.err != "":
							ui.Text(f.err).Style(style.TextColor(pal.Dim), style.Padding(2, 8, 2, sidebarInset+32))
						}
						for _, fs := range f.changed {
							a.stashFileRow(entry, fs, false)
						}
						for _, fs := range f.untracked {
							a.stashFileRow(entry, fs, true)
						}
					}
				})
			})
		})
	})
}

func (a *App) stashRow(entry git.StashEntry) {
	s := &a.git.stash
	pal := theme.Of()
	title := entry.Message
	if title == "" {
		title = entry.Ref
	}
	row := ui.Row().Style(style.Width(style.Fill), style.Radius(4), style.MinHeight(23), style.Padding(0, 8, 0, sidebarInset), style.Gap(4), style.Align(style.Center), style.Hover(style.Background(pal.Pill))).Tooltip(entry.Ref)
	if s.selected == entry.Hash {
		row.Style(style.Background(a.git.selectionColor))
	}
	row.ContextMenu(func(m *ui.Menu) {
		s.selected = entry.Hash
		a.touch()
		a.stashMenu(m, entry)
	})
	row.Children(func() {
		arrow := ui.ButtonBase().Style(style.Width(12), style.Height(20), style.Align(style.Center), style.Justify(style.Center)).KeepFocus().Label(title + " ▸")
		arrow.Children(func() {
			icon := glyph.Draw(glyph.Chevron, 9, pal.Muted)
			if s.open[entry.Hash] {
				icon.Style(style.Rotate(90))
			}
		})
		arrow.OnClick(a.do(func() { a.toggleStash(entry.Hash) }))
		b := ui.ButtonBase().Style(style.Grow(1), style.Shrink(1)).KeepFocus().Label(title)
		b.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
				ui.Text(title).Style(style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1))
				if entry.Branch != "" {
					ui.Text(entry.Branch).Style(style.TextColor(pal.Dim), style.SingleLine(true), style.Shrink(2))
				}
				ui.Box().Style(style.Grow(1))
				ui.Text(shortDate(entry.Date, time.Now())).Style(style.FontSize(widget.FontSize(11)), style.TextColor(pal.Dim), style.SingleLine(true), style.NoShrink(true))
			})
		})
		b.OnClick(a.do(func() {
			s.selected = entry.Hash
		}))
		b.OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Button == 0 && ev.Clicks == 2 {
				a.do(func() { a.toggleStash(entry.Hash) })()
			}
		})
	})
}

func (a *App) stashFileRow(entry git.StashEntry, f git.FileStat, untracked bool) {
	s := &a.git.stash
	pal := theme.Of()
	key := stashFileKey(entry.Hash, f.Path)
	status := f.Status // an untracked file comes back as added
	color := pal.GitFileColor(status)
	row := ui.Row().Style(style.Width(style.Fill), style.Radius(4), style.Padding(1, 8, 1, sidebarInset+32), style.Gap(6), style.Align(style.Center), style.Hover(style.Background(pal.Pill)))
	if s.selected == key {
		row.Style(style.Background(a.git.selectionColor))
		color = pal.Text
	}
	row.ContextMenu(func(m *ui.Menu) {
		s.selected = key
		a.touch()
		m.Item(locales.CommitShowDiff()).OnClick(a.do(func() {
			a.openStashFile(entry, f, untracked)
		}))
		m.Separator()
		a.stashMenu(m, entry)
	})
	row.Children(func() {
		b := ui.ButtonBase().Style(style.Grow(1), style.Shrink(1), style.Padding(4, 0)).KeepFocus().Label(locales.CommitOpenDiff() + " " + f.Path).TooltipTruncated()
		b.Children(func() {
			ui.Row().Style(style.Width(style.Fill), style.Gap(6), style.Align(style.Center)).Children(func() {
				glyph.File(filepath.Base(f.Path), 15)
				ui.Text(filepath.Base(f.Path)).Style(style.TextColor(color), style.SingleLine(true), style.Shrink(1))
				if dir := filepath.Dir(f.Path); dir != "." {
					ui.Text(filepath.ToSlash(dir)).Style(style.TextColor(pal.Dim), style.SingleLine(true), style.Shrink(1))
				}
			})
		})
		b.OnClick(a.do(func() {
			s.selected = key
			a.openStashFile(entry, f, untracked)
		}))
	})
}

// stashMenu is a stash's menu, as IntelliJ's Stash tab.
func (a *App) stashMenu(m *ui.Menu, entry git.StashEntry) {
	m.Item(locales.GitApply()).Disabled(a.git.busy).OnClick(a.do(func() {
		a.applyStash(entry.Ref, false, false)
	}))
	m.Item(locales.GitPop()).Disabled(a.git.busy).OnClick(a.do(func() {
		a.applyStash(entry.Ref, true, false)
	}))
	m.Item(locales.GitUnstashAsBranch() + "…").Disabled(a.git.busy).OnClick(a.do(func() {
		a.unstashAsBranch(entry.Ref)
	}))
	m.Separator()
	m.Item(locales.GitDrop()).Disabled(a.git.busy).OnClick(a.do(func() {
		a.dropStash(entry.Ref, nil)
	}))
}
