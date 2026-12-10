// INPUT: git 工作区差异块与 BlockSelection。
// OUTPUT: 工作区 diff 视图的块勾选与块回滚确认。
// POS: 按块提交 / 回滚的界面层。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/git"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

// blockState is what a working tree diff's block checkboxes show: the
// change it is of, and which blocks the commit takes.
type blockState struct {
	current, stale bool
	ch             git.Change
	sel            git.BlockSelection
	mask           string
}

func (a *App) blockState(v *gitDiffTab) blockState {
	i := slices.IndexFunc(a.git.changes, func(ch git.Change) bool { return ch.Root == v.root && ch.Path == v.name })
	b := blockState{current: i >= 0, ch: git.Change{Root: v.root, Path: v.name}}
	if b.current {
		b.ch = a.git.changes[i]
	}
	n := len(v.hunks)
	b.sel = a.git.blocks[changeID(b.ch)]
	b.stale = b.current && b.sel.Mask != "" && (b.sel.Digest != v.digest || len(b.sel.Mask) != n)
	b.mask = b.sel.Mask
	if !b.current || b.stale || b.mask == "" {
		bit := "0"
		if b.current && !b.stale && a.git.isIncluded(b.ch) {
			bit = "1"
		}
		b.mask = strings.Repeat(bit, n)
	}
	return b
}

// workingDiffView is a working tree file's diff, with a checkbox on each
// block to commit it alone, as IntelliJ's.
func (a *App) workingDiffView(v *gitDiffTab) ui.Element {
	if v.hash != "" || v.rev != "" || v.staged || len(v.hunks) == 0 || v.digest == "" {
		return editor.DiffView(v.state).Style(s.Grow(1), s.Width(s.Fill))
	}
	// moved counts the times the diff's view moved, for the blocks'
	// checkboxes to follow it.
	moved := ui.NewSignal(0)
	before := v.state.OnView
	v.state.OnView = func() {
		if before != nil {
			before()
		}
		moved.Set(moved.Peek() + 1)
	}
	ui.OnCleanup(func() { v.state.OnView = before })
	state := func() blockState { a.track(); return a.blockState(v) }
	var view ui.Element
	ui.Column().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		n := len(v.hunks)
		ui.Row().Style(s.Width(s.Fill), s.Height(25), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.Background(theme.Of().Toolbar)).Children(func() {
			ui.Text(a.text(func() string { return workspace.RelPath(a.realRoot, filepath.Join(v.root, v.name)) })).Style(s.SingleLine(true), s.Ellipsis("…"), s.Grow(1), s.MinWidth(0), s.TextColor(theme.Of().Muted))
			on(a, func() int {
				b := a.blockState(v)
				switch {
				case b.stale:
					return 1
				case b.current:
					return 2
				}
				return 0
			}, func(mode int) {
				switch mode {
				case 1:
					ui.Button(locales.DiffReviewAgain()).OnClick(a.do(func() {
						ch := a.blockState(v).ch
						delete(a.git.blocks, changeID(ch))
						a.git.included[changeID(ch)] = false
						a.showGitDiff(ch, false)
					}))
				case 2:
					all := bindFunc(a, func() ui.CheckState {
						b := a.blockState(v)
						switch {
						case b.sel.Mask != "":
							return ui.CheckMixed
						case strings.Count(b.mask, "1") == n:
							return ui.CheckOn
						}
						return ui.CheckOff
					}, func(ui.CheckState) { a.toggleIncluded([]git.Change{a.blockState(v).ch}) })
					ui.CheckboxState(all, locales.DiffCurrentVersion()).Disabled(a.flag(func() bool { return a.git.busy || a.blockState(v).ch.Status() == '!' }))
					ui.Text(a.text(func() string {
						return fmt.Sprintf(locales.DiffBlockCount(), n, strings.Count(a.blockState(v).mask, "1"))
					})).Style(s.TextColor(theme.Of().Muted))
				}
			})
		})
		ui.Box().Style(s.Grow(1), s.Width(s.Fill), s.Overflow(s.Clip)).Children(func() {
			view = editor.DiffView(v.state).Style(s.Width(s.Fill), s.Height(s.Fill))
			for index, h := range v.hunks {
				top := func() float64 {
					moved.Get()
					y := v.state.LineTop(editor.DiffNew, h.NewStart)
					if h.OldEnd > h.OldStart {
						y = min(y, v.state.LineTop(editor.DiffOld, h.OldStart))
					}
					return y - v.state.ScrollY()
				}
				shown := func() bool {
					b := state()
					if !b.current || b.ch.Status() == '!' || a.git.busy {
						return false
					}
					y := top()
					return y >= 0 && y < v.state.ViewportHeight()
				}
				ui.Show(shown, func() {
					right := func() s.Length {
						moved.Get()
						if v.state.Layout != editor.DiffSplit {
							return 12
						}
						share := v.state.SplitPercent
						if share == 0 {
							share = 50
						}
						return s.Percent(100 - share)
					}
					row := ui.Row().Style(s.Position(s.Absolute), s.Top(func() float32 { return float32(top()) }), s.Right(right), s.Gap(1), s.Align(s.Center), s.Background(theme.Of().TabBar), s.Radius(2))
					row.Children(func() {
						// A rename, creation or deletion also changes the directory entry.
						// Whole-file rollback owns those operations.
						if v.patch.OldName == v.name && v.patch.NewName == v.name {
							tip := fmt.Sprintf(locales.DiffRollbackBlock(), index+1)
							widget.GlyphButton(glyph.Forward, tip, tip, false, false).OnClick(a.do(func() { a.confirmBlockRollback(v, index) }))
						}
						tip := fmt.Sprintf(locales.DiffIncludeBlock(), index+1)
						checked := bindFunc(a, func() bool {
							mask := a.blockState(v).mask
							return index < len(mask) && mask[index] == '1'
						}, func(bool) {
							b := a.blockState(v)
							a.toggleBlock(b.ch, v, index, b.mask)
						})
						ui.Checkbox(checked, "").Label(tip).Tooltip(tip).KeepFocus()
					})
				})
			}
		})
	})
	return view
}

func (a *App) toggleBlock(ch git.Change, v *gitDiffTab, index int, mask string) {
	bits := []byte(mask)
	if bits[index] == '1' {
		bits[index] = '0'
	} else {
		bits[index] = '1'
	}
	selection := string(bits)
	if a.git.included == nil {
		a.git.included = map[string]bool{}
	}
	count := strings.Count(selection, "1")
	id := changeID(ch)
	a.git.included[id] = count > 0
	if count == 0 || count == len(bits) {
		delete(a.git.blocks, id)
	} else {
		if a.git.blocks == nil {
			a.git.blocks = map[string]git.BlockSelection{}
		}
		a.git.blocks[id] = git.BlockSelection{Digest: v.digest, Mask: selection}
	}
	a.saveConfigSoon()
}

func (a *App) confirmBlockRollback(v *gitDiffTab, index int) {
	a.confirmAction("", fmt.Sprintf(locales.DiffRollbackQuestion(), v.name), "", locales.DiscardChanges(), func() {
		path := workspace.DocPath(a.root, a.realRoot, filepath.Join(v.root, v.name))
		if d := a.docs[path]; d != nil && d.buf != nil && d.buf.Modified() {
			a.note(locales.MsgSaveOrCloseTheFileSUnsavedEdits(), true)
			return
		}
		a.git.busy = true
		ctx, gen := a.wsCtx, a.gen
		go func() {
			err := git.RollbackBlock(ctx, v.root, v.name, v.digest, index)
			var raw []byte
			var patches []editor.FilePatch
			if err == nil {
				raw, err = git.WorkingFileDiff(ctx, v.root, v.name, v.oldPath)
				if err == nil {
					patches, err = editor.ParsePatch(string(raw))
				}
			}
			a.post.Post(func() {
				if a.gen != gen {
					return
				}
				a.git.busy = false
				a.refreshGit()
				if err != nil {
					a.note(locales.MsgCouldNotDiscardGitChanges()+err.Error(), true)
					return
				}
				if d := a.docs[path]; d != nil {
					a.reloadDoc(d)
				}
				key := a.repoTabKey(v.root, diffTab(v.name, false))
				remaining := 0
				for _, group := range a.groups() {
					if group.diffs[key] == nil {
						continue
					}
					if len(patches) == 0 {
						a.closeTab(group, key)
						continue
					}
					nv := a.newGitDiffTab(patches[0], v.name, false)
					nv.root, nv.oldPath, nv.digest = v.root, v.oldPath, git.PatchDigest(raw)
					group.diffs[key] = nv
					remaining = len(nv.hunks)
				}
				id := changeID(git.Change{Root: v.root, Path: v.name})
				if sel := a.git.blocks[id]; sel.Digest == v.digest && len(sel.Mask) == len(v.hunks) {
					bits := sel.Mask[:index] + sel.Mask[index+1:]
					// Adjacent blocks may coalesce. Require a fresh choice in that case.

					a.git.included[id] = remaining == len(bits) && strings.Contains(bits, "1")
					delete(a.git.blocks, id)
					if remaining == len(bits) && strings.Contains(bits, "0") && strings.Contains(bits, "1") {
						a.git.blocks[id] = git.BlockSelection{Digest: git.PatchDigest(raw), Mask: bits}
					}
				}
			})
		}()
	})
}

// toggleDiffLayout shows every diff inline, or side by side again, and
// keeps the choice for the next ones.
func (a *App) toggleDiffLayout() {
	unified := a.cfg.DiffUnified
	switch a.cfg.DiffLayout {
	case "unified":
		unified = true
	case "split":
		unified = false
	}
	unified = !unified
	a.cfg.DiffUnified = unified
	if unified {
		a.cfg.DiffLayout = "unified"
	} else {
		a.cfg.DiffLayout = "split"
	}
	for _, g := range a.groups() {
		for _, v := range g.diffs {
			for _, d := range v.diffStates() {
				a.applyDiffPrefs(d)
			}
		}
	}
	a.saveConfig()
}

// goToChange moves the active diff's caret to the next change, or the
// previous one with dir -1, as Xcode's and Peek's Next and Previous
// Change; it wraps around.
func (a *App) goToChange(dir int) {
	v := a.focus.diffs[a.focus.active]
	if v == nil || v.state == nil {
		return
	}
	n := len(v.state.Hunks())
	if n == 0 {
		return
	}
	// i is the hunk the caret is in, else the last one before it.
	i, inside := v.state.CurrentHunk()
	switch {
	case dir > 0:
		i++
	case inside:
		i--
	}
	v.state.GoToHunk((i%n + n) % n)
}
