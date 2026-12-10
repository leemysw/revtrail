// INPUT: git 的 blame、文件历史、分支比较与补丁。
// OUTPUT: Annotate、文件历史窗口、Compare with Branch、补丁复制 / 应用。
// POS: 查看类 git 功能的界面层。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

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

type fileHistoryWindow struct {
	open    bool
	loading bool
	path    string
	root    string
	commits []git.Commit
	err     string
	seq     uint64
}

type compareWindow struct {
	open    bool
	loading bool
	root    string
	base    string
	target  string
	tab     int // 0: Files, 1: Incoming (base..target), 2: Outgoing (target..base)
	result  git.CompareResult
	err     string
	seq     uint64
}

func (a *App) repoRelativePath(absPath string) (repoRoot, relPath string, ok bool) {
	clean := filepath.Clean(absPath)
	if eval, err := filepath.EvalSymlinks(clean); err == nil {
		clean = eval
	}
	canonical := func(r string) string {
		rc := filepath.Clean(r)
		if eval, err := filepath.EvalSymlinks(rc); err == nil {
			return eval
		}
		return rc
	}
	bestRoot := ""
	bestRaw := ""
	for _, r := range a.git.roots {
		rc := canonical(r)
		if workspace.Within(rc, clean) {
			if len(rc) > len(bestRoot) {
				bestRoot = rc
				bestRaw = r
			}
		}
	}
	if bestRoot == "" && a.git.root != "" {
		rc := canonical(a.git.root)
		if workspace.Within(rc, clean) {
			bestRoot = rc
			bestRaw = a.git.root
		}
	}
	if bestRoot == "" {
		return "", "", false
	}
	rel, err := filepath.Rel(bestRoot, clean)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", "", false
	}
	return bestRaw, filepath.ToSlash(rel), true
}

func (a *App) toggleGitBlame() {
	if a.focus == nil || a.focus.active == "" {
		return
	}
	d := a.docs[a.focus.active]
	if d == nil || d.buf == nil || d.untitled {
		return
	}
	d.blameOpen = !d.blameOpen
	if !d.blameOpen {
		return
	}
	root, rel, ok := a.repoRelativePath(d.path)
	if !ok {
		d.blameErr = "file is outside repository"
		return
	}
	d.blameSeq++
	d.blameLoading, d.blameErr = true, ""
	seq, gen, ctx := d.blameSeq, a.gen, a.wsCtx
	go func() {
		lines, err := git.Blame(ctx, root, rel)
		byLine := make(map[int]git.BlameLine, len(lines))
		for _, l := range lines {
			byLine[l.Line] = l
		}
		a.post.Post(func() {
			if a.gen != gen || d.blameSeq != seq {
				return
			}
			d.blameLoading = false
			if err != nil {
				d.blameErr = gitErrLine(err)
				d.blameLines = nil
				return
			}
			d.blameLines = byLine
		})
	}()
}

// blameView is where the blame strip's rows are: the editor's view, and
// what the strip shows of the file's blame.
type blameView struct {
	scrollY, viewH float64
	version        uint64
	lines          int
	loading        bool
	err            string
}

// blameStrip is the annotations beside a file's lines, as IntelliJ's
// Annotate with Git Blame. moved changes as the editor's view moves.
func (a *App) blameStrip(d *doc, st *editor.State, moved *ui.Signal[int]) {
	pal := theme.Of()
	ui.Column().Style(s.Width(175), s.Height(s.Fill), s.Background(pal.TabBar), s.BorderColor(pal.Hairline), s.Overflow(s.Clip), s.BorderWidth(0, 1, 0, 0)).Children(func() {
		ui.DynamicOn(func() blameView {
			moved.Get()
			a.track()
			return blameView{st.ScrollY(), st.ViewportHeight(), d.buf.Version(), len(d.blameLines), d.blameLoading, d.blameErr}
		}, func(v blameView) {
			switch {
			case v.loading && v.lines == 0:
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(locales.MsgReadingHistory()).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted))
				})
				return
			case v.err != "":
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(8, 8)).Children(func() {
					ui.Text(v.err).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted))
				})
				return
			}
			lineCount := d.buf.LineCount()
			// first is the first line the view shows any of.
			first := sort.Search(lineCount, func(line int) bool { return st.LineTop(line+1) > v.scrollY })
			prevHash := ""
			repoRoot, _, _ := a.repoRelativePath(d.path)
			for line := first; line < lineCount; line++ {
				top := float32(st.LineTop(line) - v.scrollY)
				if float64(top) >= v.viewH {
					break
				}
				h := float32(st.LineTop(line+1)-v.scrollY) - top
				if h <= 0 {
					continue
				}
				bl, ok := d.blameLines[line+1]
				same := ok && bl.Hash == prevHash
				if ok {
					prevHash = bl.Hash
				} else {
					prevHash = ""
				}
				row := ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Top(top), s.Width(175), s.Height(h), s.Padding(0, 6), s.Gap(4), s.Align(s.Center))
				if !same {
					row.Style(s.BorderWidth(1, 0, 0, 0), s.BorderColor(pal.Hairline.Alpha(0.5)))
				}
				if ok && bl.Hash != strings.Repeat("0", 40) {
					row.Style(s.Cursor(s.CursorPointer)).Tooltip(fmt.Sprintf("%s · %s · %s\n%s", bl.Short, bl.Author, shortDate(bl.Time, time.Now()), bl.Summary))
					hash := bl.Hash
					row.OnClick(a.do(func() { a.openCommitByHashIn(repoRoot, hash) }))
				}
				if !ok || same {
					continue
				}
				row.Children(func() {
					label := bl.Short
					if bl.Author != "" {
						label += " " + bl.Author
					}
					ui.Text(label).Style(s.FontSize(widget.FontSize(10)), s.SingleLine(true), s.Grow(1), s.Shrink(1), s.TextColor(pal.Text))
					if !bl.Time.IsZero() {
						ui.Text(shortDate(bl.Time, time.Now())).Style(s.FontSize(widget.FontSize(10)), s.SingleLine(true), s.TextColor(pal.Muted))
					}
				})
			}
		})
	})
}

func (a *App) openCommitByHashIn(root, hash string) {
	if root == "" {
		root = a.git.root
	}
	if root == "" || hash == "" {
		return
	}
	ctx, gen := a.wsCtx, a.gen
	go func() {
		cm, err := git.ReadCommit(ctx, root, hash)
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			if err != nil {
				a.notify(locales.MsgGit()+gitErrLine(err), true)
				return
			}
			a.openCommit(cm)
		})
	}()
}

func (a *App) openFileHistory() {
	if a.focus == nil || a.focus.active == "" {
		a.note(locales.GitOpenFileForHistory(), true)
		return
	}
	a.openFileHistoryOf(a.focus.active)
}

func (a *App) openFileHistoryOf(path string) {
	root, rel, ok := a.repoRelativePath(path)
	if !ok {
		a.note(locales.GitFileOutsideRepo(), true)
		return
	}
	f := &a.git.fileHistory
	f.open, f.loading, f.root, f.path, f.err = true, true, root, rel, ""
	f.commits = nil
	f.seq++
	seq, gen, ctx := f.seq, a.gen, a.wsCtx
	go func() {
		commits, err := git.FileHistory(ctx, root, rel, 0, 100)
		a.post.Post(func() {
			if a.gen != gen || f.seq != seq {
				return
			}
			f.loading = false
			if err != nil {
				f.err = gitErrLine(err)
				return
			}
			f.commits = commits
		})
	}()
}

func (a *App) fileHistoryModal() {
	f := &a.git.fileHistory
	if !f.open {
		return
	}
	dismiss := func() { f.open = false }
	a.modal(locales.GitFileHistory(), 680, 440, dismiss, nil, func() {
		a.modalHeader(fmt.Sprintf(locales.GitHistoryOf(), filepath.Base(f.path)), f.path, dismiss)
		on(a, func() string {
			switch {
			case f.loading:
				return locales.MsgReadingHistory()
			case f.err != "":
				return f.err
			case len(f.commits) == 0:
				return locales.MsgNoCommits()
			}
			return ""
		}, func(hint string) {
			if hint != "" {
				modalHint(hint)
				return
			}
			a.commitList(func() []git.Commit { return f.commits }, dismiss)
		})
	})
}

// commitList is a dialog's list of commits; choosing one opens it.
func (a *App) commitList(commits func() []git.Commit, dismiss func()) {
	pal := theme.Of()
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(pal.Hairline), s.Radius(5), s.Overflow(s.Clip)).Children(func() {
		items := func() []git.Commit { a.track(); return commits() }
		ui.List(items, commitKey, func(cm git.Commit, _ ui.ListRow) {
			row := ui.Row().Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.Pill))).Label(cm.Subject)
			row.OnClick(a.do(func() {
				dismiss()
				a.openCommit(cm)
			}))
			row.Children(func() {
				ui.Text(cm.Short).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted))
				ui.Text(cm.Subject).Style(s.SingleLine(true), s.Grow(1), s.Shrink(1))
				ui.Text(cm.Author).Style(s.MaxWidth(110), s.SingleLine(true), s.TextColor(pal.Muted))
				ui.Text(shortDate(cm.Date, time.Now())).Style(s.SingleLine(true), s.TextColor(pal.Muted))
			})
		}).Style(s.Grow(1), s.Width(s.Fill))
	})
}

func (a *App) promptCompareBranches() {
	if a.git.root == "" {
		return
	}
	base := a.git.branch
	if base == "" {
		base = "HEAD"
	}
	a.ask(&gitPrompt{
		title: locales.GitCompareWithBranch(), detail: fmt.Sprintf(locales.GitBase(), base), placeholder: locales.GitBranchOrTag(), submitLabel: locales.GitCompareAction(),
		submit: func(target string, _ bool) { a.openCompareWith(target) },
	})
}

func (a *App) openCompareWith(target string) {
	if strings.TrimSpace(target) == "" {
		return
	}
	base := a.git.branch
	if base == "" {
		base = "HEAD"
	}
	a.openCompare(base, target)
}

// openDiffWithWorkingTree lists the files the working tree differs in
// from ref, as IntelliJ's Show Diff with Working Tree.
func (a *App) openDiffWithWorkingTree(ref string) { a.openCompare(ref, "") }

// openCompare compares base with target, the working tree when "".
func (a *App) openCompare(base, target string) {
	if a.git.root == "" {
		return
	}
	w := &a.git.compare
	w.open, w.loading, w.root, w.base, w.target, w.tab, w.err = true, true, a.git.root, base, target, 0, ""
	w.result = git.CompareResult{}
	w.seq++
	seq, gen, ctx, root := w.seq, a.gen, a.wsCtx, a.git.root
	go func() {
		res, err := git.CompareRefs(ctx, root, base, target)
		a.post.Post(func() {
			if a.gen != gen || w.seq != seq {
				return
			}
			w.loading = false
			if err != nil {
				w.err = gitErrLine(err)
				return
			}
			w.result = res
		})
	}()
}

func (a *App) openCompareFileDiff(root, base, target string, f git.FileStat) {
	if a.focus == nil {
		return
	}
	g := a.focus
	a.git.diffSeq++
	seq, gen, ctx := a.git.diffSeq, a.gen, a.wsCtx
	go func() {
		out, err := git.CompareFileDiff(ctx, root, base, target, f)
		patches, parseErr := editor.ParsePatch(string(out))
		a.post.Post(func() {
			if a.gen != gen || a.git.diffSeq != seq || a.layout.find(g) == nil {
				return
			}
			if err != nil {
				a.note(locales.MsgGitDiff()+gitErrLine(err), true)
				return
			}
			if parseErr != nil || len(patches) == 0 || patches[0].Binary {
				a.note(locales.MsgNoTextDiffAvailableFor()+f.Path, true)
				return
			}
			if g.diffs == nil {
				g.diffs = map[string]*gitDiffTab{}
			}
			key := diffTabPrefix + "compare:" + base + ".." + target + ":" + f.Path
			v := a.newGitDiffTab(patches[0], f.Path, false)
			v.root, v.rev = root, compareLabel(base, target)
			g.diffs[key] = v
			g.addTab(key, len(g.order))
			a.activateIn(g, key)
		})
	}()
}

func compareLabel(base, target string) string {
	if target == "" {
		target = locales.GitWorkingTree()
	}
	return base + " ↔ " + target
}

func (a *App) compareBranchesModal() {
	w := &a.git.compare
	if !w.open {
		return
	}
	pal := theme.Of()
	dismiss := func() { w.open = false }
	a.modal(locales.GitCompareBranches(), 740, 480, dismiss, nil, func() {
		a.modalHeader(compareLabel(w.base, w.target), "", dismiss)
		if w.target != "" {
			// The tabs name their counts, which come as the comparison does.
			on(a, func() [3]int { return [3]int{len(w.result.Files), len(w.result.Forward), len(w.result.Backward)} }, func(n [3]int) {
				ui.Segmented(bind(a, &w.tab, nil),
					fmt.Sprintf(locales.GitChangedFiles(), n[0]),
					fmt.Sprintf(locales.GitOnlyInBranch(), w.target, n[1]),
					fmt.Sprintf(locales.GitOnlyInBranch(), w.base, n[2]),
				)
			})
		}
		commits := func() []git.Commit {
			if w.tab == 2 {
				return w.result.Backward
			}
			return w.result.Forward
		}
		on(a, func() string {
			switch {
			case w.loading:
				return locales.MsgLoading()
			case w.err != "":
				return w.err
			case w.tab == 0 && len(w.result.Files) == 0:
				return locales.GitNoFileDiffs()
			case w.tab == 0:
				return "files"
			case len(commits()) == 0:
				return locales.MsgNoCommits()
			}
			return "commits"
		}, func(state string) {
			switch state {
			case "commits":
				a.commitList(commits, dismiss)
			case "files":
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(pal.Hairline), s.Radius(5), s.Overflow(s.Clip)).Children(func() {
					files := func() []git.FileStat { a.track(); return w.result.Files }
					ui.List(files, func(f git.FileStat) git.FileStat { return f }, func(f git.FileStat, _ ui.ListRow) {
						row := ui.Row().Style(s.Width(s.Fill), s.Padding(5, 8), s.Gap(8), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Hover(s.Background(pal.Pill))).Label(f.Path)
						row.OnClick(a.do(func() {
							dismiss()
							a.openCompareFileDiff(w.root, w.base, w.target, f)
						}))
						row.Children(func() {
							glyph.File(filepath.Base(f.Path), 14)
							ui.Text(f.Path).Style(s.SingleLine(true), s.Grow(1), s.Shrink(1))
							if f.Added >= 0 {
								ui.Textf("+%d", f.Added).Style(s.TextColor(a.edTheme.Added))
								ui.Textf("−%d", f.Deleted).Style(s.TextColor(a.edTheme.Deleted))
							}
						})
					}).Style(s.Grow(1), s.Width(s.Fill))
				})
			default:
				modalHint(state)
			}
		})
	})
}

func (a *App) copyWorkingPatch() {
	if len(a.git.changes) == 0 {
		a.note(locales.GitNoPatchChanges(), true)
		return
	}
	changes := a.git.includedChanges()
	if len(changes) == 0 {
		changes = slices.Clone(a.git.changes)
	}
	ctx, batches, amend, gen := a.wsCtx, a.commitBatches(changes), a.git.amend, a.gen
	go func() {
		patch, err := commitDiff(ctx, batches, amend)
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			if err != nil {
				a.notify(locales.MsgGit()+gitErrLine(err), true)
				return
			}
			a.services.WriteClipboard(patch)
			a.note(locales.GitCopiedPatch(), false)
		})
	}()
}

func (a *App) copyCommitPatch(root, hash string) {
	if root == "" || hash == "" {
		return
	}
	ctx, gen := a.wsCtx, a.gen
	go func() {
		patch, err := git.CommitPatch(ctx, root, hash)
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			if err != nil {
				a.notify(locales.MsgGit()+gitErrLine(err), true)
				return
			}
			a.services.WriteClipboard(string(patch))
			a.note(fmt.Sprintf(locales.GitCopiedCommitPatch(), shortHash(hash)), false)
		})
	}()
}

func (a *App) promptApplyPatch() {
	if a.git.root == "" {
		return
	}
	ctx, root := a.wsCtx, a.git.root
	initial := a.services.ReadClipboard()
	if !strings.Contains(initial, "diff --git") && !strings.Contains(initial, "@@ ") {
		initial = ""
	}
	a.ask(&gitPrompt{
		title:       locales.GitApplyPatchTitle(),
		detail:      locales.GitApplyPatchDetail(),
		placeholder: "diff --git ...",
		submitLabel: locales.GitApplyPatchAction(),
		value:       initial,
		multiline:   true,
		submit: func(patch string, _ bool) {
			a.runBranchJob(locales.GitAppliedPatch(), func() error { return git.ApplyPatchText(ctx, root, patch) })
		},
	})
}
