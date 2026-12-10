// INPUT: git 日志、多仓库根与过滤条件。
// OUTPUT: 底部 Git 工具窗口（显示、隐藏与面板）及其日志：分支栏（收起时为竖排 Branches 窄条）、筛选、提交列表与详情（按目录的文件树 + 提交信息）。
// POS: IntelliJ Git Log 的对应实现。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"fmt"
	"maps"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/git"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

type logSource struct{ root, roots, head, branch, refs, upstream string }

// logScope is which repositories the log reads, as IntelliJ's log covers
// every root unless a filter picks some: repo is the one the Repositories
// filter keeps, or "" for all, and update the commits an update brought.
type logScope struct {
	repo   string
	update *logUpdate
}

// logUpdate is what View Commits shows after Update Project: the range
// each repository moved by.
type logUpdate struct {
	label  string
	ranges map[string]string // root → old..new
}

type gitLogWindow struct {
	source, marked            logSource // marked: the source incoming and outgoing are of
	filter, loaded            git.LogFilter
	scope, loadedScope        logScope
	skips                     map[string]int // the commits read of each repository
	refQuery                  string
	textDraft, textShown      string // the text filter's field, and the filter it last showed
	refs                      []string
	refTips                   map[string]string     // full ref → its commit
	branchInfo                map[string]git.Branch // local branch's full ref → it, for Update Selected
	refSel                    string                // the ref the branches tree has selected
	refFolded                 map[string]bool       // the branches tree's sections and folders, by key
	refsCollapsed, flatRefs   bool                  // Collapse All; Group by Directory off
	showMine                  bool                  // Show My Branches
	mine                      map[string]bool       // the user's branches, by full ref
	mineFor, me               string                // the refs mine was read for; the user's name
	branchesHidden            bool
	hideDetails               bool // View Options › Show Details off
	hideAuthor, hideDate      bool // columns View Options hides
	hideHash                  bool
	seek                      string // the commit Go to Hash looks for, reading pages until it comes
	seekPages                 int
	foldedFiles               map[string]bool // the details' folders, by path; "" is the root
	filesCollapsed, flatFiles bool            // Collapse All: folders not in foldedFiles are folded; flatFiles: Group by Directory off
	fileSel                   string          // the details' selected file
	left, center, details     float32
	list                      *ui.ListElement[git.Commit, string]
	table                     ui.Element
	selection                 int
	reveal                    int // 1 + the commit to scroll to once the list has it, 0 for none
	restoreHash               string
	incoming, outgoing        map[string]bool
	commits                   []git.Commit
	lanes                     []string
	lanesW                    int // the most lanes a row has, for the graph's width
	horizontal                *ui.ScrollState
	detail                    *commitView
	loading, done             bool
	err                       string
	cancel                    context.CancelFunc
	seq                       uint64
}

// showGitLogPanel shows the Git tool window at the bottom, in the
// Terminal tool window's place when that is there too.
func (a *App) showGitLogPanel() {
	tp := &a.term
	if tp.open && !a.cfg.TerminalRight {
		tp.open, tp.focused, tp.focus = false, false, nil
		if tp.maximized == terminalWin {
			tp.maximized = noToolWin
		}
	}
	tp.log = true
	tp.usages = false
}

func (a *App) hideGitWindow() {
	a.term.log = false
	if a.term.maximized == gitWin {
		a.term.maximized = noToolWin
	}
}

// gitPanel is the Git tool window, drawn in a tool window's background,
// where its splits' dividers show.
func (a *App) gitPanel() {
	ui.Column().Key("git-window").Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(theme.Of().Sidebar)).Children(func() { a.gitLogWindow() })
}

func (a *App) showGitWorktrees() {
	a.git.worktreesClosed, a.git.logTab = false, logTabWorktrees
	a.showGitLogPanel()
}

func (a *App) openGitSettings() {
	a.settingsGo("vcs")
	a.host.OpenSettings()
}

// The Git tool window's tabs.
const (
	logTabLog = iota
	logTabWorktrees
)

// gitLogWindow is the Git tool window, as IntelliJ's: its title, its Log
// and Worktrees tabs, + for another log and the list of tabs, then its
// options and Hide; under them the chosen tab.
func (a *App) gitLogWindow() {
	pal := theme.Of()
	ui.Row().Style(s.Height(editorTabBarHeight), s.Width(s.Fill), s.Gap(2), s.Padding(0, 6, 0, 10), s.Align(s.Center), s.Background(pal.TabBar), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Text("Git").Style(s.FontWeight(s.Bold), s.SingleLine(true), s.Margin(0, 6, 0, 0))
		a.live(func() {
			a.logWindowTab(logTabLog, locales.GitWindowLog(), false)
			if !a.git.worktreesClosed {
				a.logWindowTab(logTabWorktrees, locales.GitWindowWorktrees(), true)
			}
			toolWindowAction(glyph.Plus, locales.GitLogNewTab(), locales.GitLogNewTab(), 0, false).OnClick(a.do(func() {
				a.hideGitWindow()
				a.openGitLog()
			}))
			toolWindowAction(glyph.Restore, locales.GitLogTabList(), locales.GitLogTabList(), 0, false).Menu(func(m *ui.Menu) {
				m.Item(locales.GitWindowLog()).Checked(a.gitLogTab() == logTabLog).OnClick(a.do(func() {
					a.git.logTab = logTabLog
				}))
				m.Item(locales.GitWindowWorktrees()).Checked(a.gitLogTab() == logTabWorktrees).OnClick(a.do(func() {
					a.git.worktreesClosed, a.git.logTab = false, logTabWorktrees
				}))
			})
			ui.Box().Style(s.Grow(1))
			ui.Row().Style(s.Gap(toolWindowActionGap), s.NoShrink(true), s.Align(s.Center)).Children(func() {
				toolWindowAction(glyph.MoreVertical, locales.ToolOptions(), locales.ToolOptions(), 0, false).Menu(func(m *ui.Menu) {
					m.Item(locales.MsgOpenInTab()).OnClick(a.do(func() {
						a.hideGitWindow()
						a.openGitLog()
					}))
					label := locales.TermMaximize()
					if a.term.maximized == gitWin {
						label = locales.TermRestore()
					}
					m.Item(label).OnClick(a.do(func() {
						a.term.toggleMaximized(gitWin)
					}))
				})
				toolWindowAction(glyph.Hide, locales.GitWindowHide(), locales.GitWindowHide(), 0, false).OnClick(a.do(a.hideGitWindow))
			})
		})
	})
	on(a, a.gitLogTab, func(tab int) {
		if tab == logTabWorktrees {
			a.worktreesView()
			return
		}
		a.gitLogBody(&a.git.logWindow)
	})
}

// gitLogTab is the Git tool window's tab shown: the log once Worktrees is
// closed.
func (a *App) gitLogTab() int {
	if a.git.worktreesClosed {
		return logTabLog
	}
	return a.git.logTab
}

// logWindowTab is a tab of the Git tool window's header: its name over
// the accent line while chosen, and a close button on a closable one.
func (a *App) logWindowTab(tab int, label string, closable bool) {
	pal := theme.Of()
	on := a.gitLogTab() == tab
	b := ui.ButtonBase().Label(label).Style(s.Height(editorTabBarHeight), s.Padding(0, 8), s.Gap(4), s.Align(s.Center), s.NoShrink(true), s.Hover(s.Background(pal.Pill))).KeepFocus()
	if on {
		b.Style(s.Background(pal.Pill))
	}
	b.Children(func() {
		ui.Text(label).Style(s.SingleLine(true))
		if closable {
			close := ui.ButtonBase().Label(locales.Close()+" "+label).Style(s.Width(16), s.Height(16), s.Align(s.Center), s.Justify(s.Center), s.Radius(3))
			close.Children(func() { glyph.Draw(glyph.CloseSmall, 16, pal.Muted) })
			close.OnClick(a.do(func() { a.git.worktreesClosed = true }))
		}
		if on {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(0), s.Height(2), s.Background(pal.TabIndicator))
		}
	})
	b.OnClick(a.do(func() {
		a.git.logTab = tab
	}))
}

// gitLogBody is IntelliJ's log, the same in the tool window and in an
// editor tab: the branches, the commits of every repository, and the
// chosen commit's files and message.
func (a *App) gitLogBody(v *gitLogWindow) {
	if v.left == 0 {
		v.left, v.center, v.details = 28, 69, 66
	}
	a.sync(func() { a.syncLogWindow(v) })
	on(a, func() string {
		switch {
		case a.git.root != "":
			return ""
		case a.git.err != "":
			return a.git.err
		}
		return locales.MsgLoading()
	}, func(msg string) {
		if msg != "" {
			logWindowHint(msg)
			return
		}
		main := func() {
			on(a, func() bool { return v.hideDetails }, func(hide bool) {
				if hide {
					a.logWindowCommits(v)
					return
				}
				widget.SplitPanes(ui.SplitPercent, bind(a, &v.center, nil), func() { a.logWindowCommits(v) }, func() { a.logWindowDetails(v) }).Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		}
		on(a, func() bool { return v.branchesHidden }, func(hidden bool) {
			if hidden {
				ui.Row().Style(s.Align(s.Stretch), s.Grow(1), s.Width(s.Fill)).Children(func() {
					a.logBranchesStrip(v)
					ui.Column().Style(s.Grow(1), s.Basis(0), s.Height(s.Fill)).Children(main)
				})
				return
			}
			widget.SplitPanes(ui.SplitPercent, bind(a, &v.left, nil), func() { a.logWindowBranches(v) }, main).Style(s.Grow(1), s.Width(s.Fill))
		})
	})
}

// syncLogWindow keeps a log with the repository: it reads the branches
// and commits again as they or its filters change, and the chosen
// commit's details.
func (a *App) syncLogWindow(v *gitLogWindow) {
	if a.git.root == "" {
		return
	}
	src := logSource{a.git.root, strings.Join(a.git.roots, "\x00"), a.git.head, a.git.branch, a.git.refs, a.git.upstream}
	if v.scope.repo != "" && !slices.Contains(a.git.roots, v.scope.repo) {
		v.scope.repo = ""
	}
	if v.source != src {
		v.source = src
		v.incoming, v.outgoing, v.marked = nil, nil, src
		if src.upstream != "" && (a.git.ahead > 0 || a.git.behind > 0) {
			v.marked = logSource{}
			gen, ctx := a.gen, a.wsCtx
			go func() {
				incoming, outgoing := git.Incoming(ctx, src.root), git.Unpushed(ctx, src.root)
				a.post.Post(func() {
					if a.gen == gen && v.source == src {
						v.incoming, v.outgoing, v.marked = incoming, outgoing, src
					}
				})
			}()
		}
		v.refs, v.refTips = nil, map[string]string{}
		v.addRefs(src.refs)
		if len(a.git.roots) > 1 {
			// As IntelliJ's, the branches of every repository, each name
			// once: choosing one shows it in the repositories that have it.
			gen, ctx, roots := a.gen, a.wsCtx, a.git.roots
			go func() {
				var others []string
				for _, r := range roots {
					if r != src.root {
						if refs, err := git.Refs(ctx, r); err == nil {
							others = append(others, refs)
						}
					}
				}
				a.post.Post(func() {
					if a.gen != gen || v.source != src {
						return
					}
					for _, refs := range others {
						v.addRefs(refs)
					}
					v.keepRefSelection()
				})
			}()
		} else {
			v.keepRefSelection()
		}
		if v.showMine {
			a.loadMyBranches(v)
		}
		gen, ctx := a.gen, a.wsCtx
		go func() {
			bs, _ := git.Branches(ctx, src.root)
			me := git.UserName(ctx, src.root)
			a.post.Post(func() {
				if a.gen != gen || v.source != src {
					return
				}
				v.branchInfo, v.me = map[string]git.Branch{}, me
				for _, b := range bs {
					v.branchInfo[branchRef(b)] = b
				}
			})
		}()
		a.loadWindowLog(v, true)
	} else if v.loaded != v.filter || v.loadedScope != v.scope {
		a.loadWindowLog(v, true)
	}
	if v.filter.Text != v.textShown {
		v.textDraft, v.textShown = v.filter.Text, v.filter.Text
	}
	if v.textDraft == "" && v.filter.Text != "" {
		v.filter.Text, v.textShown = "", ""
	}
	if v.err == "" && v.selection >= 0 && v.selection < len(v.commits) {
		cm := v.commits[v.selection]
		if v.detail == nil || v.detail.commit.Hash != cm.Hash {
			v.restoreHash = ""
			v.detail = a.readCommitViewAt(a.commitRoot(cm), cm)
			v.foldedFiles, v.filesCollapsed = nil, false
		}
	}
}

func (a *App) loadWindowLog(v *gitLogWindow, reset bool) {
	delay := false
	if reset {
		if v.cancel != nil {
			v.cancel()
		}
		delay = v.loaded.Author != v.filter.Author
		v.restoreHash = ""
		if v.loaded == v.filter && v.loadedScope == v.scope && v.detail != nil {
			v.restoreHash = v.detail.commit.Hash
		}
		v.commits, v.lanes, v.lanesW, v.detail = nil, nil, 0, nil
		v.selection = -1
		v.loaded, v.loadedScope, v.done, v.err = v.filter, v.scope, false, ""
		v.skips = map[string]int{}
	} else if v.loading || v.done {
		return
	}
	v.seq++
	v.loading = true
	gen, seq, src, filter, skip := a.gen, v.seq, v.source, v.filter, len(v.commits)
	roots, ranges := a.logRoots(v), map[string]string(nil)
	if v.scope.update != nil {
		ranges = v.scope.update.ranges
	}
	skips := maps.Clone(v.skips)
	ctx, cancel := context.WithCancel(a.wsCtx)
	v.cancel = cancel
	lanes := v.lanes
	go func() {
		defer cancel()
		if delay {
			select {
			case <-ctx.Done():
				return
			case <-time.After(160 * time.Millisecond):
			}
		}
		var commits []git.Commit
		var err error
		done := false
		switch {
		case len(roots) != 1 || ranges != nil || roots[0] != src.root:
			commits, done, err = mergedLog(ctx, roots, ranges, filter, skips)
		case src.head != "" || src.refs != "" && filter.Ref != "HEAD" && filter.Ref != "refs/heads/"+src.branch:
			commits, err = git.FilteredLog(ctx, src.root, filter, skip, historyPage)
			done = len(commits) < historyPage
		default:
			done = true
		}
		if filter.Text == "" && filter.Author == "" && filter.Since == "" {
			lanes = git.Graph(commits, lanes)
		}
		a.post.Post(func() {
			if a.gen != gen || seq != v.seq {
				return
			}
			v.loading, v.cancel = false, nil
			if err != nil {
				v.err = gitErrLine(err)
				v.done = true
				return
			}
			if v.restoreHash != "" {
				for i, cm := range commits {
					if cm.Hash == v.restoreHash {
						v.selection = skip + i
						v.restoreHash = ""
						break
					}
				}
			}
			v.commits = append(v.commits, commits...)
			v.lanes, v.skips = lanes, skips
			for _, cm := range commits {
				v.lanesW = max(v.lanesW, len(cm.Before), len(cm.After), cm.Lane+1)
			}
			v.done = done
			if v.seek != "" {
				if i := slices.IndexFunc(commits, func(cm git.Commit) bool { return cm.Hash == v.seek }); i >= 0 {
					v.selection, v.seek = skip+i, ""
					v.reveal = skip + i + 1
				} else if done || v.seekPages >= 50 {
					a.note(fmt.Sprintf(locales.GitLogNotFound(), shortHash(v.seek)), true)
					v.seek = ""
				} else {
					v.seekPages++
					a.loadWindowLog(v, false)
				}
			}
		})
	}()
}

// logRoots are the repositories a log reads.
func (a *App) logRoots(v *gitLogWindow) []string {
	switch {
	case v.scope.update != nil:
		var roots []string
		for _, r := range a.git.roots {
			if v.scope.update.ranges[r] != "" {
				roots = append(roots, r)
			}
		}
		return roots
	case v.scope.repo != "":
		return []string{v.scope.repo}
	case len(a.git.roots) > 1:
		return a.git.roots
	}
	return []string{a.git.root}
}

// mergedLog reads the next page of several repositories' logs, newest
// first, as IntelliJ's log of every root: each keeps its own order, and
// skips counts how many of each the pages so far took. Under an update,
// each repository shows the range it moved by.
func mergedLog(ctx context.Context, roots []string, ranges map[string]string, filter git.LogFilter, skips map[string]int) ([]git.Commit, bool, error) {
	pages := make([][]git.Commit, len(roots))
	more := make([]bool, len(roots))
	for i, r := range roots {
		f := filter
		switch {
		case ranges != nil:
			f.Ref = ranges[r]
		case f.Ref == "" && !git.HasRef(ctx, r, "HEAD"):
			continue
		case f.Ref != "" && !git.HasRef(ctx, r, f.Ref):
			continue // a branch another repository has
		}
		page, err := git.FilteredLog(ctx, r, f, skips[r], historyPage)
		if err != nil {
			return nil, true, fmt.Errorf("%s: %w", filepath.Base(r), err)
		}
		pages[i], more[i] = page, len(page) == historyPage
	}
	var commits []git.Commit
	for len(commits) < historyPage {
		next := -1
		for i, page := range pages {
			if len(page) > 0 && (next < 0 || page[0].Date.After(pages[next][0].Date)) {
				next = i
			}
		}
		if next < 0 {
			break
		}
		commits = append(commits, pages[next][0])
		pages[next] = pages[next][1:]
		skips[roots[next]]++
	}
	done := true
	for i := range roots {
		if more[i] || len(pages[i]) > 0 {
			done = false
		}
	}
	return commits, done, nil
}

// addRefs adds the refs git.Refs read that the log has not yet, with
// their tips: the first repository's where several have one.
func (v *gitLogWindow) addRefs(refs string) {
	for line := range strings.SplitSeq(refs, "\n") {
		fields := strings.Split(line, "\x00")
		if len(fields) != 3 || fields[2] != "" {
			continue
		}
		if _, ok := v.refTips[fields[0]]; !ok {
			v.refs = append(v.refs, fields[0])
			v.refTips[fields[0]] = fields[1]
		}
	}
}

// keepRefSelection drops the branch filter and selection once no
// repository has their branch.
func (v *gitLogWindow) keepRefSelection() {
	if v.filter.Ref != "" && v.filter.Ref != "HEAD" && v.refTips[v.filter.Ref] == "" {
		v.filter.Ref = ""
	}
	if v.refSel == "" || v.refSel != "HEAD" && v.refTips[v.refSel] == "" {
		v.refSel = v.filter.Ref
	}
}

func logWindowHint[V s.StringValue](msg V) {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(msg).Style(s.TextColor(theme.Of().Muted), s.SingleLine(true), s.Shrink(1)).TooltipTruncated()
	})
}

func (a *App) branchMenu(v *gitLogWindow, m *ui.Menu) {
	m.Item(locales.GitWindowAll()).Checked(v.filter.Ref == "").OnClick(a.do(func() {
		v.filter.Ref = ""
	}))
	m.Item(locales.GitWindowHEAD()).Checked(v.filter.Ref == "HEAD").OnClick(a.do(func() {
		v.filter.Ref = "HEAD"
	}))
	for _, ref := range v.refs {
		m.Item(strings.TrimPrefix(ref, "refs/")).Checked(v.filter.Ref == ref).OnClick(a.do(func() {
			v.filter.Ref = ref
		}))
	}
}

func (a *App) repositoryMenu(v *gitLogWindow, m *ui.Menu) {
	m.Item(locales.GitWindowAll()).Checked(v.scope.repo == "").OnClick(a.do(func() {
		v.scope.repo = ""
	}))
	for _, r := range a.git.roots {
		m.Item(a.repoLabel(r)).Checked(v.scope.repo == r).OnClick(a.do(func() {
			v.scope.repo = r
		}))
	}
}

func (a *App) dateMenu(v *gitLogWindow, m *ui.Menu) {
	for _, d := range []struct{ title, since string }{{locales.GitWindowAnyDate(), ""}, {locales.GitWindowWeek(), "7 days ago"}, {locales.GitWindowMonth(), "30 days ago"}} {
		m.Item(d.title).Checked(v.filter.Since == d.since).OnClick(a.do(func() {
			v.filter.Since = d.since
		}))
	}
}

func (a *App) logWindowCommits(v *gitLogWindow) {
	ui.Column().Ref(&v.table).Style(s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip)).Children(func() {
		table := v.table
		width := func() float32 { return table.Size().Get().Width }
		a.logToolbar(v, width)
		on(a, func() *logUpdate { return v.scope.update }, func(u *logUpdate) {
			if u == nil {
				return
			}
			ui.Row().Style(s.Width(s.Fill), s.Height(26), s.Padding(0, 8), s.Gap(6), s.Align(s.Center), s.Background(theme.Of().Pill)).Children(func() {
				glyph.Draw(glyph.Pull, 12, s.Palette.Accent)
				ui.Text(locales.GitUpdateInfo()+" · "+u.label).Style(s.SingleLine(true), s.Shrink(1), s.Grow(1))
				widget.GlyphButton(glyph.Close, locales.GitShowAllCommits(), locales.GitShowAllCommits(), false, false).OnClick(a.do(func() { v.scope.update = nil }))
			})
		})
		a.when(func() bool {
			return v.filter.Text != "" || v.filter.Author != "" || v.filter.Since != "" || v.filter.Paths != ""
		}, func() {
			ui.Text(locales.GitLogFilteredGraph()).Style(s.TextColor(theme.Of().Muted), s.Padding(4, 12), s.Width(s.Fill))
		})
		on(a, func() string {
			switch {
			case v.err != "":
				return v.err
			case len(v.commits) == 0 && v.loading:
				return locales.MsgReadingHistory()
			case len(v.commits) == 0 && a.git.head == "" && a.git.refs == "":
				return locales.MsgNoCommits()
			case len(v.commits) == 0:
				return locales.MsgNoMatches()
			}
			return ""
		}, func(msg string) {
			switch msg {
			case "":
				a.logTable(v, width)
			case locales.MsgNoCommits(), locales.MsgNoMatches():
				ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
					ui.Text(msg).Style(s.TextColor(theme.Of().Muted))
					if msg == locales.MsgNoCommits() {
						ui.ButtonBase().Label(locales.GitWindowCommit()).OnClick(a.do(func() { a.showCommitNavigator() })).Children(func() { ui.Text(locales.GitWindowCommit()).Style(s.TextColor(s.Palette.Accent)) })
					}
				})
			default:
				logWindowHint(msg)
			}
		})
	})
}

// commitKey tells a commit of the log from the others, of every
// repository.
func commitKey(cm git.Commit) string { return cm.Root + "\x00" + cm.Hash }

// logTable is the log's commits, as IntelliJ's table: as wide as its
// columns need, scrolling sideways where the log is narrower.
func (a *App) logTable(v *gitLogWindow, width func() float32) {
	columns := func() logTableColumns {
		a.track()
		columns := logColumns(width(), v.lanesW)
		if v.hideAuthor {
			columns.author = 0
		}
		if v.hideDate {
			columns.date = 0
		}
		if v.hideHash {
			columns.hash = 0
		}
		return columns
	}
	graphVisible := a.flag(func() bool {
		return v.filter.Text == "" && v.filter.Author == "" && v.filter.Since == "" && v.filter.Paths == ""
	})
	ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1), s.Width(s.Fill)).TrackScroll(scrollOf(&v.horizontal)).Label(locales.GitLogTable()).Children(func() {
		ui.Column().Style(s.Width(func() float32 { return max(width(), columns().minimumWidth()) }), s.NoShrink(true), s.Height(s.Fill), s.Padding(0, 4)).Children(func() {
			listThemed().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				commits := func() []git.Commit { a.track(); return v.commits }
				chosen := bindFunc(a, func() string {
					if v.selection >= 0 && v.selection < len(v.commits) {
						return commitKey(v.commits[v.selection])
					}
					return ""
				}, func(key string) {
					v.selection = slices.IndexFunc(v.commits, func(cm git.Commit) bool { return commitKey(cm) == key })
				})
				v.list = ui.List(commits, commitKey, func(cm git.Commit, _ ui.ListRow) {
					a.logRow(v, cm, columns, graphVisible)
				}).Select(chosen).EndReached(func(int) {
					if !v.done && !v.loading {
						a.do(func() { a.loadWindowLog(v, false) })()
					}
				}).Style(s.Grow(1), s.Width(s.Fill)).Label(locales.MsgCommits())
				list := v.list
				ui.Watch(func() int { a.track(); return v.reveal }, func(i, _ int) {
					if i > 0 {
						v.reveal = 0
						list.ScrollTo(i-1, s.Center)
					}
				})
			})
		})
	})
}

// logToolbar is the log's toolbar, as IntelliJ's: the text filter with
// its .* and Cc, the Branch, User, Date and Paths filters, IntelliSort,
// then Refresh, Cherry-Pick, View Options and Go to Hash/Branch/Tag.
// Where it is narrow the filters fold into one menu.
func (a *App) logToolbar(v *gitLogWindow, width func() float32) {
	ui.Row().Style(s.Height(editorTabBarHeight), s.Width(s.Fill), s.Padding(0, 6), s.Gap(2), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
		// The field holds what is typed; Enter applies it, and emptying it
		// clears the filter at once (syncLogWindow).
		a.logSearchField(bind(a, &v.textDraft, nil), locales.MsgFilterCommits(), locales.GitWindowQuery(), func() {
			v.filter.Text, v.textShown = v.textDraft, v.textDraft
		}, func() {
			filterOption(".*", locales.MsgRegularExpression(), a.flag(func() bool { return v.filter.Regexp })).OnClick(a.do(func() {
				v.filter.Regexp = !v.filter.Regexp
			}))
			filterOption("Cc", locales.MsgMatchCase(), a.flag(func() bool { return v.filter.CaseSensitive })).OnClick(a.do(func() {
				v.filter.CaseSensitive = !v.filter.CaseSensitive
			}))
		}).Style(s.Grow(1), s.Basis(0), s.MinWidth(150), s.MaxWidth(300), s.Margin(0, 4, 0, 0))
		// The filters fold into one menu before they squeeze the field.
		folded := func() bool {
			fold := float32(600)
			if len(a.git.roots) > 1 {
				fold += 110 // Repositories
			}
			w := width()
			return w > 0 && w < fold
		}
		on(a, folded, func(folded bool) {
			a.live(func() { a.logFilters(v, folded) })
		})
		a.live(func() { a.logActions(v) })
	})
}

// logFilters are the log's filters, in one menu where folded.
func (a *App) logFilters(v *gitLogWindow, folded bool) {
	if folded {
		active := v.filter.Ref != "" || v.filter.Since != "" || v.filter.Author != "" || v.filter.Paths != "" || v.scope.repo != ""
		logFilterButton(locales.MsgFilters(), active).Menu(func(m *ui.Menu) {
			m.Submenu(locales.GitWindowBranchFilter(), func(m *ui.Menu) { a.branchMenu(v, m) })
			m.Submenu(locales.GitWindowUser(), func(m *ui.Menu) { a.userMenu(v, m) })
			m.Submenu(locales.GitWindowDate(), func(m *ui.Menu) { a.dateMenu(v, m) })
			m.Submenu(locales.GitLogPaths(), func(m *ui.Menu) { a.pathsMenu(v, m) })
			if len(a.git.roots) > 1 {
				m.Submenu(locales.GitWindowRepositories(), func(m *ui.Menu) { a.repositoryMenu(v, m) })
			}
		})
		return
	}
	branch := locales.GitWindowBranchFilter()
	if v.filter.Ref != "" {
		branch += ": " + strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(v.filter.Ref, "refs/heads/"), "refs/remotes/"), "refs/tags/")
	}
	logFilterButton(branch, v.filter.Ref != "").Menu(func(m *ui.Menu) { a.branchMenu(v, m) })
	user := locales.GitWindowUser()
	if v.filter.Author != "" {
		user += ": " + v.filter.Author
	}
	logFilterButton(user, v.filter.Author != "").Menu(func(m *ui.Menu) { a.userMenu(v, m) })
	logFilterButton(locales.GitWindowDate(), v.filter.Since != "").Menu(func(m *ui.Menu) { a.dateMenu(v, m) })
	paths := locales.GitLogPaths()
	if v.filter.Paths != "" {
		paths += ": " + strings.ReplaceAll(strings.TrimSpace(v.filter.Paths), "\n", ", ")
	}
	logFilterButton(paths, v.filter.Paths != "").Menu(func(m *ui.Menu) { a.pathsMenu(v, m) })
	if len(a.git.roots) > 1 {
		logFilterButton(locales.GitWindowRepositories(), v.scope.repo != "").Menu(func(m *ui.Menu) { a.repositoryMenu(v, m) })
	}
}

// logActions are the log toolbar's IntelliSort, then Refresh,
// Cherry-Pick, View Options and Go to Hash/Branch/Tag.
func (a *App) logActions(v *gitLogWindow) {
	logToggle(glyph.IntelliSort, locales.GitLogIntelliSort(), !v.filter.DateOrder, false).OnClick(a.do(func() {
		v.filter.DateOrder = !v.filter.DateOrder
	}))
	ui.Box().Style(s.Grow(1), s.MinWidth(4))
	toolWindowAction(glyph.Refresh, locales.CommitRefresh(), locales.CommitRefresh(), 0, v.loading).OnClick(a.do(func() {
		a.refreshGit()
		a.loadWindowLog(v, true)
	}))
	var selected *git.Commit
	if v.selection >= 0 && v.selection < len(v.commits) {
		selected = &v.commits[v.selection]
	}
	pick := selected != nil && !a.git.busy && a.git.onBranch() && a.commitRoot(*selected) == a.git.root && len(selected.Parents) < 2 && !v.outgoing[selected.Hash]
	toolWindowAction(glyph.CherryPick, locales.GitCherryPick(), locales.GitCherryPick(), 0, !pick).OnClick(a.do(func() {
		a.cherryPick(*selected)
	}))
	toolWindowAction(glyph.CommitView, locales.CommitViewOptions(), locales.CommitViewOptions(), 0, false).Menu(func(m *ui.Menu) {
		m.Item(locales.GitLogShowDetails()).Checked(!v.hideDetails).OnClick(a.do(func() {
			v.hideDetails = !v.hideDetails
		}))
		m.Separator()
		m.Item(locales.GitLogAuthorColumn()).Checked(!v.hideAuthor).OnClick(a.do(func() {
			v.hideAuthor = !v.hideAuthor
		}))
		m.Item(locales.GitWindowDate()).Checked(!v.hideDate).OnClick(a.do(func() {
			v.hideDate = !v.hideDate
		}))
		m.Item(locales.GitLogHashColumn()).Checked(!v.hideHash).OnClick(a.do(func() {
			v.hideHash = !v.hideHash
		}))
	})
	toolWindowAction(glyph.Search, locales.GitLogGoTo(), locales.GitLogGoTo(), 0, false).OnClick(a.do(func() {
		a.promptGoToCommit(v)
	}))
}

// logFilterButton is a filter of the log's toolbar: its name, with what
// it keeps once set, over a down arrow.
func logFilterButton(label string, active bool) ui.Element {
	pal := theme.Of()
	b := ui.ButtonBase().Label(label).TooltipTruncated().Style(s.Height(24), s.Padding(0, 2, 0, 6), s.Gap(1), s.Radius(4), s.Align(s.Center), s.NoShrink(true), s.Hover(s.Background(pal.Pill))).KeepFocus()
	if active {
		b.Style(s.Background(pal.SelectedRow))
	}
	b.Children(func() {
		ui.Text(label).Style(s.SingleLine(true), s.Ellipsis("…"), s.MaxWidth(160))
		glyph.Draw(glyph.Restore, 16, pal.Muted)
	})
	return b
}

// userMenu is IntelliJ's User filter: anyone, me, the authors of the
// commits read so far, or a name to type.
func (a *App) userMenu(v *gitLogWindow, m *ui.Menu) {
	m.Item(locales.GitLogAll()).Checked(v.filter.Author == "").OnClick(a.do(func() {
		v.filter.Author = ""
	}))
	if v.me != "" {
		m.Item(locales.GitLogMe()).Checked(v.filter.Author == v.me).OnClick(a.do(func() {
			v.filter.Author = v.me
		}))
	}
	var authors []string
	for _, cm := range v.commits {
		if cm.Author != v.me && !slices.Contains(authors, cm.Author) {
			authors = append(authors, cm.Author)
		}
		if len(authors) == 10 {
			break
		}
	}
	slices.Sort(authors)
	if len(authors) > 0 {
		m.Separator()
	}
	for _, name := range authors {
		m.Item(name).Checked(v.filter.Author == name).OnClick(a.do(func() {
			v.filter.Author = name
		}))
	}
	m.Separator()
	m.Item(locales.GitLogSelectUser()).OnClick(a.do(func() {
		a.ask(&gitPrompt{title: locales.GitWindowUser(), placeholder: locales.GitLogAuthor(), submitLabel: locales.GitLogApply(), value: v.filter.Author, optional: true,
			submit: func(name string, _ bool) { v.filter.Author = strings.TrimSpace(name) }})
	}))
}

// pathsMenu is IntelliJ's Paths filter: every path, or the folders and
// files typed, one per line.
func (a *App) pathsMenu(v *gitLogWindow, m *ui.Menu) {
	m.Item(locales.GitLogAll()).Checked(v.filter.Paths == "").OnClick(a.do(func() {
		v.filter.Paths = ""
	}))
	if v.filter.Paths != "" {
		m.Item(strings.ReplaceAll(strings.TrimSpace(v.filter.Paths), "\n", ", ")).Checked(true)
	}
	m.Item(locales.GitLogSelectPaths()).OnClick(a.do(func() {
		a.ask(&gitPrompt{title: locales.GitLogPaths(), detail: locales.GitLogPathsDetail(), placeholder: "internal/app", submitLabel: locales.GitLogApply(), value: v.filter.Paths, optional: true, multiline: true,
			submit: func(paths string, _ bool) { v.filter.Paths = strings.TrimSpace(paths) }})
	}))
}

// promptGoToCommit is IntelliJ's Go to Hash/Branch/Tag.
func (a *App) promptGoToCommit(v *gitLogWindow) {
	a.ask(&gitPrompt{title: locales.GitLogGoTo(), placeholder: locales.GitLogGoToHint(), submitLabel: locales.GitLogGo(),
		submit: func(rev string, _ bool) {
			gen, ctx, root := a.gen, a.wsCtx, a.git.root
			rev = strings.TrimSpace(rev)
			go func() {
				hash, err := git.ResolveCommit(ctx, root, rev)
				a.post.Post(func() {
					if a.gen != gen {
						return
					}
					if err != nil {
						a.notify(locales.MsgGit()+gitErrLine(err), true)
						return
					}
					if !slices.ContainsFunc(v.commits, func(cm git.Commit) bool { return cm.Hash == hash }) {
						// As IntelliJ, a commit the filters hide is shown with them reset.
						v.filter = git.LogFilter{DateOrder: v.filter.DateOrder}
						v.scope.update = nil
					}
					a.seekCommit(v, hash)
				})
			}()
		}})
}

// logDetailsToolbar is the toolbar over a commit's files, as IntelliJ's:
// Show Diff, Revert Selected Changes, Show History and View Options, then
// Expand and Collapse All.
func (a *App) logDetailsToolbar(v *gitLogWindow, d *commitView) {
	ui.Row().Style(s.Height(editorTabBarHeight), s.Width(s.Fill), s.Padding(0, 6), s.Gap(toolWindowActionGap), s.Align(s.Center)).Children(func() {
		a.live(func() { a.logDetailsActions(v, d) })
	})
}

func (a *App) logDetailsActions(v *gitLogWindow, d *commitView) {
	var sel *git.FileStat
	for i := range d.details.Files {
		if d.details.Files[i].Path == v.fileSel {
			sel = &d.details.Files[i]
		}
	}
	toolWindowAction(glyph.ShowDiff, locales.CommitShowDiff(), locales.CommitShowDiff(), 0, sel == nil).OnClick(a.do(func() {
		a.term.maximized = noToolWin
		a.openCommitFile(d.root, a.focus, d.commit, *sel)
	}))
	toolWindowAction(glyph.Revert, locales.GitLogRevertSelected(), locales.GitLogRevertSelected(), 0, sel == nil || a.git.busy).OnClick(a.do(func() {
		ctx, root, hash, p := a.wsCtx, d.root, d.commit.Hash, sel.Path
		a.startGitJob(gitJob{done: fmt.Sprintf(locales.GitLogReverted(), path.Base(p)), run: func() error { return git.RevertFiles(ctx, root, hash, []string{p}) }})
	}))
	toolWindowAction(glyph.CommitHistory, locales.GitLogShowHistory(), locales.GitLogShowHistory(), 0, sel == nil || sel.Status == 'D').OnClick(a.do(func() {
		a.openFileHistoryOf(filepath.Join(d.root, filepath.FromSlash(sel.Path)))
	}))
	toolWindowAction(glyph.CommitView, locales.CommitViewOptions(), locales.CommitViewOptions(), 0, false).Menu(func(m *ui.Menu) {
		m.Item(locales.CommitGroupDirectory()).Checked(!v.flatFiles).OnClick(a.do(func() {
			v.flatFiles = !v.flatFiles
		}))
	})
	ui.Box().Style(s.Grow(1))
	toolWindowAction(glyph.ExpandChanges, locales.CommitExpandAll(), locales.CommitExpandAll(), 0, v.flatFiles).OnClick(a.do(func() {
		v.foldedFiles, v.filesCollapsed = nil, false
	}))
	toolWindowAction(glyph.CollapseChanges, locales.CommitCollapseAll(), locales.CommitCollapseAll(), 0, v.flatFiles).OnClick(a.do(func() {
		v.foldedFiles, v.filesCollapsed = nil, true
	}))
}

func (a *App) logWindowDetails(v *gitLogWindow) {
	widget.SplitPanes(ui.SplitVerticalPercent, bind(a, &v.details, nil), func() {
		on(a, func() *commitView { return v.detail }, func(d *commitView) {
			if d == nil {
				logWindowHint(locales.GitWindowSelect())
				return
			}
			on(a, func() string {
				switch {
				case d.loading:
					return locales.MsgReadingTheCommit()
				case d.err != "":
					return d.err
				}
				return ""
			}, func(msg string) {
				if msg != "" {
					logWindowHint(msg)
					return
				}
				ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					a.logDetailsToolbar(v, d)
					a.logFileList(v, d)
				})
			})
		})
	}, func() {
		on(a, func() *commitView { return v.detail }, func(d *commitView) {
			if d == nil {
				logWindowHint(locales.GitWindowDetails())
				return
			}
			ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(4)).Children(func() {
					ui.Text(d.commit.Subject).Style(s.FontWeight(s.Bold)).Selectable()
					ui.Text(d.commit.Short + " · " + d.commit.Author + " · " + d.commit.Date.Format("2006-01-02 15:04")).Style(s.TextColor(theme.Of().Muted)).Selectable()
					on(a, func() string { return messageBody(d.details.Body, d.commit.Subject) }, func(body string) {
						if body != "" {
							ui.Text(body).Selectable().Style(s.Width(s.Fill))
						}
					})
				})
			})
		})
	}).Style(s.Width(s.Fill), s.Height(s.Fill))
}

// logFileList is the chosen commit's files, as a tree by folder.
func (a *App) logFileList(v *gitLogWindow, d *commitView) {
	rows := func() []commitFileRow {
		a.track()
		folded := func(dir string) bool {
			if f, ok := v.foldedFiles[dir]; ok {
				return f
			}
			return v.filesCollapsed && dir != ""
		}
		return commitFileTree(d.details.Files, folded, v.flatFiles)
	}
	ui.List(rows, commitFileRow.key, func(r commitFileRow, _ ui.ListRow) {
		a.logFileRow(v, d, r)
	}).Style(s.Width(s.Fill), s.Grow(1)).Label(locales.MsgDFileSChanged(len(d.details.Files)))
}

// key tells a row of a commit's file tree from the others, as it shows.
func (r commitFileRow) key() string {
	if r.file != nil {
		return fmt.Sprintf("file:%s:%d:%s", r.file.Path, r.depth, r.name)
	}
	return fmt.Sprintf("dir:%s:%d:%d:%v:%s", r.dir, r.depth, r.count, r.folded, r.name)
}

// commitFileRow is a row of a commit's file tree: a folder, with how
// many files it holds, or a file.
type commitFileRow struct {
	dir, name string // dir: the folder's path, "" for the root and files
	depth     int
	count     int
	folded    bool
	file      *git.FileStat
}

// commitFileTree is IntelliJ's tree of a commit's files: a root with
// their count, then folders, a chain of single folders as one, each
// before its files; flat, the files under the root by path. folded says
// which folders are closed.
func commitFileTree(files []git.FileStat, folded func(dir string) bool, flat bool) []commitFileRow {
	sorted := slices.Clone(files)
	slices.SortFunc(sorted, func(l, r git.FileStat) int { return strings.Compare(l.Path, r.Path) })
	rows := []commitFileRow{{count: len(sorted), folded: folded("")}}
	if rows[0].folded {
		return rows
	}
	if flat {
		for i := range sorted {
			rows = append(rows, commitFileRow{name: sorted[i].Path, depth: 1, file: &sorted[i]})
		}
		return rows
	}
	var walk func(prefix string, files []git.FileStat, depth int)
	walk = func(prefix string, files []git.FileStat, depth int) {
		for i := 0; i < len(files); {
			part, _, nested := strings.Cut(files[i].Path[len(prefix):], "/")
			if !nested {
				i++
				continue
			}
			base := prefix + part + "/"
			end := i + 1
			for end < len(files) && strings.HasPrefix(files[end].Path, base) {
				end++
			}
			dir := path.Dir(files[i].Path)
			for !strings.HasPrefix(files[end-1].Path, dir+"/") {
				dir = path.Dir(dir)
			}
			row := commitFileRow{dir: dir, name: strings.TrimPrefix(dir, prefix), depth: depth, count: end - i, folded: folded(dir)}
			rows = append(rows, row)
			if !row.folded {
				walk(dir+"/", files[i:end], depth+1)
			}
			i = end
		}
		for i := range files {
			if !strings.Contains(files[i].Path[len(prefix):], "/") {
				rows = append(rows, commitFileRow{name: path.Base(files[i].Path), depth: depth, file: &files[i]})
			}
		}
	}
	walk("", sorted, 1)
	return rows
}

func (a *App) logFileRow(v *gitLogWindow, d *commitView, r commitFileRow) {
	pal := theme.Of()
	row := ui.ButtonBase().Style(s.Height(logRowHeight), s.Width(s.Fill), s.Padding(0, 8, 0, float32(4+16*r.depth)), s.Gap(4), s.Align(s.Center), s.Justify(s.Start), s.Radius(4), s.Hover(s.Background(pal.Pill)))
	if f := r.file; f != nil {
		row.Style(s.When(a.flag(func() bool { return f.Path == v.fileSel }), s.Background(pal.ListSelection)))
		label := f.Path
		if f.OldPath != "" {
			label = f.OldPath + " → " + f.Path
		}
		row.Label(locales.MsgOpen2() + f.Path + locales.MsgAsADiff()).Tooltip(label)
		row.Children(func() {
			ui.Box().Style(s.Width(16), s.NoShrink(true))
			glyph.File(r.name, 16)
			ui.Text(r.name).Style(s.TextColor(pal.GitFileColor(f.Status)), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1))
			if f.OldPath != "" {
				ui.Text("← "+f.OldPath).Style(s.TextColor(pal.Muted), s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1))
			}
		})
		row.OnClick(a.do(func() {
			v.fileSel = f.Path
			a.term.maximized = noToolWin
			a.openCommitFile(d.root, a.focus, d.commit, *f)
		}))
		return
	}
	name := r.name
	if r.dir == "" {
		name = locales.MsgDFileS(r.count)
	}
	row.Label(name).Tooltip(r.dir)
	row.Children(func() {
		arrow := glyph.Restore
		if r.folded {
			arrow = glyph.Forward
		}
		glyph.Draw(arrow, 16, pal.Muted)
		glyph.Draw(glyph.Folder, 16, pal.Muted)
		if r.dir == "" {
			ui.Text(name).Style(s.TextColor(pal.Muted), s.SingleLine(true))
			return
		}
		ui.Text(name).Style(s.SingleLine(true), s.Ellipsis("…"), s.Shrink(1))
		ui.Text(locales.MsgDFileS(r.count)).Style(s.TextColor(pal.Muted), s.SingleLine(true), s.NoShrink(true))
	})
	row.OnClick(a.do(func() {
		if v.foldedFiles == nil {
			v.foldedFiles = map[string]bool{}
		}
		v.foldedFiles[r.dir] = !r.folded
	}))
}
