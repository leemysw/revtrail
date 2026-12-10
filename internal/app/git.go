// INPUT: internal/git 的状态读取与工作区监听。
// OUTPUT: gitState、仓库选择、刷新（只在前台窗口定时刷新、回到前台立即刷新）、基准版本、改动 diff 标签与提交流程。
// POS: Git 集成的核心状态；其他 git_*.go 都基于它。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/git"
	"revtrail/internal/glyph"
	"revtrail/internal/mergeui"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

type gitState struct {
	// detected are the repositories in the workspace, and roots those
	// its directory mappings keep: all but the excluded.
	detected, roots, excluded             []string
	scanned                               time.Time
	touched                               bool // files changed since scanned
	requestedRoot                         string
	push                                  *pushWindow
	merge                                 *mergeui.Window
	messageHistory                        []string
	messageHistoryOpen, generatingMessage bool
	logWindow                             gitLogWindow

	optionsOpen                             bool
	commitAuthor, commitError               string
	signOff, checkWhitespace, checkGoFormat bool
	groupByDirectory, showIgnored, amend    bool
	ignored                                 []git.Change
	foldedChanges                           map[string]bool
	changeTreeExpansion                     changeTreeExpansion
	root, branch, message                   string
	headMessage                             string
	amendFilled                             bool
	op                                      git.RepoOp
	prompt                                  *gitPrompt
	choice                                  *gitChoiceDialog
	remoteDialog                            *remotesDialog
	clone                                   *cloneDialog
	rebase                                  *rebaseDialog
	stashes                                 stashWindow
	stashTab                                bool // the Commit tool window shows its Stash tab
	stash                                   stashPanel
	favorites                               map[string]bool // full ref → marked or unmarked as favorite; see isFavorite
	logTab                                  int             // the Git tool window's tab: logTabLog or logTabWorktrees
	worktreesClosed                         bool            // its Worktrees tab is closed
	worktrees                               worktreePanel
	compare                                 compareWindow
	fileHistory                             fileHistoryWindow
	head                                    string // HEAD's commit, so committed versions are read again only when it moves
	refs                                    string
	changes                                 []git.Change
	blocks                                  map[string]git.BlockSelection
	included                                map[string]bool // explicit choices by repository path
	selected                                map[string]bool
	rows, nextRows                          changeTreeRows
	treeHandle                              ui.Element
	refocusTree                             bool
	treeCursor, scrollToChange              string
	deletions                               []changeDeletion
	selectionAnchor                         string
	commitSplit                             float32
	repositories                            map[string]worktreeSnapshot
	err                                     string
	loading, pending, busy                  bool
	diffSeq                                 uint64
	peek                                    *gitPeek
	picker                                  branchPicker
	// upstream is the branch HEAD's tracks, and ahead and behind how
	// far apart they are; remotes are the repository's, origin first.
	upstream          string
	upstreamGone      bool
	ahead, behind     int
	remotes           []string
	web               string // the web page of the repository, or ""
	shallow           bool   // current root is a shallow clone (.git/shallow)
	unfetchedIncoming bool   // ls-remote detected newer remote commits not fetched yet
	syncing           string // what talks to the remote now: Fetching, Pulling, Pushing
	autoFetch         bool
	autoFetching      bool
	afterFetch        func() // what the user asked for during autoFetching, run once it ends
	lastFetch         time.Time
	dirtyAll          bool
	dirtyRepos        map[string]bool
	configDirty       map[string]bool
	lastIgnoredMode   bool
	refreshTimer      *time.Timer
	// Line totals for each working file relative to HEAD.
	counts map[string]git.FileStat
	// pendingTabs are the Git tabs of the last session, read once the
	// repository is known.
	pendingTabs []pendingTab
}

type worktreeSnapshot struct {
	head            string
	files           map[string]byte
	basePaths       map[string]string // original HEAD path for renames/copies, empty for additions
	branch          string            // the branch HEAD is on, or its short hash
	upstream        string            // the branch its HEAD tracks, as Update Project pulls
	upstreamGone    bool              // tracked remote branch was deleted / pruned on remote
	ahead, behind   int
	changes         []git.Change
	ignored         []git.Change
	remotes         []string
	web             string
	shallow         bool
	unfetchedRemote bool
	configLoaded    bool
}

func (a *App) selectRepository(root string) {
	if root == a.git.root {
		return
	}
	g := &a.git
	g.amend, g.amendFilled = false, false
	g.headMessage = ""
	g.messageHistory = nil
	if !slices.Contains(g.roots, root) {
		g.lastFetch = time.Time{}
	}
	g.requestedRoot = root
	g.root, g.head, g.branch, g.upstream, g.refs, g.web, g.commitError = "", "", "", "", "", "", ""
	g.shallow, g.unfetchedIncoming, g.upstreamGone = false, false, false
	g.op = git.OpNormal
	g.prompt = nil
	g.choice = nil
	g.stashes = stashWindow{}
	g.compare = compareWindow{}
	g.fileHistory = fileHistoryWindow{}
	g.rebase = nil
	g.remotes = nil
	g.diffSeq++
	g.peek = nil
	a.refreshGit()
}

// editorRepository is the repository of the file in the editor, as
// IntelliJ's toolbar Git widget shows in a workspace of several; else the
// current one.
func (a *App) editorRepository() string {
	if len(a.git.roots) > 1 && a.focus != nil && a.docs[a.focus.active] != nil {
		if root, _ := a.treeGitStatus(a.focus.active); root != "" && slices.Contains(a.git.roots, root) {
			return root
		}
	}
	return a.git.root
}

type gitPeek struct {
	index    int
	version  uint64
	detailed bool
	original *editor.State
	doc      *doc
	group    *group
	line     int
	diff     *editor.DiffState
	scroll   *ui.ScrollState
	scrollY  float32 // where scroll starts
}

type gitDiffTab struct {
	digest string
	hunks  []editor.DiffHunk
	root   string
	state  *editor.DiffState // nil for a commit
	patch  editor.FilePatch
	name   string
	staged bool
	rev    string        // the commit's short hash, for a file of a commit
	commit *commitView   // a commit, which shows in place of a diff
	log    *gitLogWindow // a log in an editor tab, its own filters and selection
	// What the tab shows, to read it again in the next session: the
	// commit's full hash and a renamed file's old path.
	hash    string
	oldPath string
	pending bool // restored, and waiting to be read
}

// label tells what a diff compares: the commit, the index or the
// working tree.
func (v *gitDiffTab) label() string {
	switch {
	case v.rev != "":
		return v.rev
	case v.staged:
		return locales.GitStaged()
	}
	return locales.GitWorkingTree()
}

// page reports whether the tab shows a commit or the log, not a file's
// diff.
func (v *gitDiffTab) page() bool { return v.commit != nil || v.log != nil }

// diffStates are the diffs the tab shows: its own, or the log's of the
// commit chosen.
func (v *gitDiffTab) diffStates() []*editor.DiffState {
	switch {
	case v.state != nil:
		return []*editor.DiffState{v.state}
	}
	return nil
}

func (a *App) newGitDiffTab(p editor.FilePatch, name string, staged bool) *gitDiffTab {
	d := &editor.DiffState{Theme: a.edTheme}
	a.applyDiffPrefs(d)
	d.SetPatch(p)
	d.GoToHunk(0)
	return &gitDiffTab{root: a.git.root, hunks: d.Hunks(), state: d, patch: p, name: name, staged: staged}
}

// foreground marks the window as in front or behind; as IntelliJ does on
// frame activation, coming to the front refreshes Git at once, while
// behind it skips the periodic refresh.
func (a *App) foreground(front bool) {
	was := a.background
	a.background = !front
	if front && was && a.root != "" {
		a.refreshGit()
		a.refreshUnwatched()
	}
}

func (a *App) startGit() {
	if watchFiles == nil {
		return
	}
	a.git.autoFetch = true
	a.refreshGit()
	ctx, gen := a.wsCtx, a.gen
	go func() {
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				a.post.Post(func() {
					// IntelliJ polls nothing: the watch brings HEAD, the
					// index and refs. Only what it cannot see is read again.
					if a.gen == gen && !a.background && a.gitUnwatched() {
						a.refreshGit()
					}
				})
			}
		}
	}()
}

func (a *App) showCommitNavigator() {
	a.term.maximized = noToolWin
	a.sidebarOff, a.navigator = false, navGit
	a.git.refocusTree = true
	a.saveNamedFiles()
	a.refreshGit()
}

const gitRefreshDebounce = 150 * time.Millisecond

func (a *App) refreshGit() {
	a.git.dirtyAll = true
	if a.git.refreshTimer != nil {
		a.git.refreshTimer.Stop()
		a.git.refreshTimer = nil
	}
	a.startGitRefresh()
}

func (a *App) scheduleGitRefresh() {
	if watchFiles == nil {
		a.startGitRefresh()
		return
	}
	if a.git.refreshTimer != nil {
		a.git.refreshTimer.Reset(gitRefreshDebounce)
		return
	}
	gen := a.gen
	a.git.refreshTimer = time.AfterFunc(gitRefreshDebounce, func() {
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			a.git.refreshTimer = nil
			a.startGitRefresh()
		})
	})
}

func (a *App) startGitRefresh() {
	if a.root == "" || a.wsCtx == nil {
		return
	}
	if a.git.loading || a.git.busy {
		a.git.pending = true
		return
	}
	a.git.loading = true
	ctx, root, gen := a.wsCtx, a.root, a.gen
	wanted, detected, excluded := a.git.requestedRoot, a.git.detected, slices.Clone(a.git.excluded)
	// Walking the tree for repositories is costly in a large project: a
	// watched one walks again, at most once a minute, only after files
	// changed (applyEvents), so an idle project does not walk at all.
	scan := a.git.scanned.IsZero() || time.Since(a.git.scanned) > time.Minute && (!a.watching || a.git.touched)
	if scan {
		a.git.scanned, a.git.touched = time.Now(), false
	}
	previousHead := a.git.head
	includeIgnored := a.git.showIgnored
	counting := a.navigator == navGit && !a.sidebarOff

	dirtyAll := a.git.dirtyAll || scan || len(a.git.repositories) == 0 || a.git.root == "" || includeIgnored != a.git.lastIgnoredMode
	dirtyRepos := a.git.dirtyRepos
	configDirty := a.git.configDirty
	a.git.dirtyAll = false
	a.git.dirtyRepos = nil
	a.git.configDirty = nil
	prevSnapshots := maps.Clone(a.git.repositories)

	go func() {
		if scan {
			detected = git.Roots(ctx, root)
		}
		var roots []string
		for _, d := range detected {
			if !slices.Contains(excluded, d) {
				roots = append(roots, d)
			}
		}
		dir := wanted
		if !slices.Contains(roots, dir) {
			dir = ""
		}
		if dir == "" && len(roots) > 0 {
			dir = roots[0]
		}
		var (
			r, b string
			err  error
		)
		primarySnap := git.Snapshot{}
		havePrimarySnap := false
		switch {
		case dir == "" && len(detected) > 0:
			err = errors.New(locales.GitNoMappedRoots())
		case dir == "":
			top, rerr := git.TopLevel(ctx, root)
			if rerr != nil {
				err = rerr
			} else {
				r = top
				primarySnap, err = git.ReadSnapshot(ctx, r)
				if err == nil {
					b = primarySnap.Branch
					havePrimarySnap = true
				}
			}
		default:
			if _, statErr := os.Stat(filepath.Join(dir, ".git")); statErr != nil {
				err = fmt.Errorf("repository unavailable: %s", dir)
			} else if !dirtyAll && !dirtyRepos[dir] && !configDirty[dir] {
				if prev, ok := prevSnapshots[dir]; ok && prev.configLoaded {
					r, b = dir, prev.branch
				} else {
					primarySnap, err = git.ReadSnapshot(ctx, dir)
					if err == nil {
						r, b = dir, primarySnap.Branch
						havePrimarySnap = true
					}
				}
			} else {
				primarySnap, err = git.ReadSnapshot(ctx, dir)
				if err == nil {
					r, b = dir, primarySnap.Branch
					havePrimarySnap = true
				}
			}
		}
		var (
			head, headMessage, upstream, web, refs string
			refsErr                                error
			ahead, behind                          int
			upstreamGone                           bool
			shallow, unfetchedIncoming             bool
			op                                     git.RepoOp
			remotes                                []string
			messages                               []string
			changes, ignored                       []git.Change
		)
		repos := roots
		if r != "" && !slices.Contains(repos, r) {
			repos = append([]string{r}, repos...)
		}
		repositories := make(map[string]worktreeSnapshot, len(repos))
		counts := map[string]git.FileStat{}
		for _, repo := range repos {
			prev, hasPrev := prevSnapshots[repo]
			if !dirtyAll && !dirtyRepos[repo] && !configDirty[repo] && hasPrev && prev.configLoaded {
				repositories[repo] = prev
				changes = append(changes, prev.changes...)
				if includeIgnored {
					ignored = append(ignored, prev.ignored...)
				}
				if repo == r {
					upstream, upstreamGone, ahead, behind = prev.upstream, prev.upstreamGone, prev.ahead, prev.behind
					remotes, web, shallow, unfetchedIncoming = prev.remotes, prev.web, prev.shallow, prev.unfetchedRemote
				}
				if counting && len(prev.changes) > 0 {
					for name, stat := range git.LineCounts(ctx, repo, prev.head) {
						counts[filepath.Join(repo, filepath.FromSlash(name))] = stat
					}
				}
				continue
			}

			var statusSnap git.Snapshot
			if repo == r && havePrimarySnap {
				statusSnap = primarySnap
			} else {
				statusSnap, _ = git.ReadSnapshot(ctx, repo)
			}

			snapshot := worktreeSnapshot{
				head:            statusSnap.Head,
				branch:          statusSnap.Branch,
				upstream:        statusSnap.Upstream,
				upstreamGone:    statusSnap.UpstreamGone,
				ahead:           statusSnap.Ahead,
				behind:          statusSnap.Behind,
				files:           make(map[string]byte, len(statusSnap.Changes)),
				basePaths:       make(map[string]string),
				shallow:         git.IsShallow(repo),
				unfetchedRemote: prev.unfetchedRemote,
				remotes:         prev.remotes,
				web:             prev.web,
				configLoaded:    prev.configLoaded,
			}
			if snapshot.behind > 0 || snapshot.upstream == "" || snapshot.upstream != prev.upstream {
				snapshot.unfetchedRemote = false
			}
			if dirtyAll || configDirty[repo] || !snapshot.configLoaded {
				snapshot.remotes = git.Remotes(ctx, repo)
				remote := "origin"
				if up, _, ok := strings.Cut(snapshot.upstream, "/"); ok {
					remote = up
				} else if len(snapshot.remotes) > 0 {
					remote = snapshot.remotes[0]
				}
				if remote != "" && len(snapshot.remotes) > 0 {
					snapshot.web = git.RemoteWebURL(ctx, repo, remote)
				} else {
					snapshot.web = ""
				}
				snapshot.configLoaded = true
			}
			if repo == r {
				b = snapshot.branch
				upstream, upstreamGone, ahead, behind = snapshot.upstream, snapshot.upstreamGone, snapshot.ahead, snapshot.behind
				remotes, web, shallow, unfetchedIncoming = snapshot.remotes, snapshot.web, snapshot.shallow, snapshot.unfetchedRemote
			}
			files := snapshot.files
			var rows []git.Change
			var repoIgnored []git.Change
			for _, ch := range statusSnap.Changes {
				if ch.OldPath != "" {
					snapshot.basePaths[ch.Path] = ch.OldPath
				} else if ch.Index == 'A' {
					snapshot.basePaths[ch.Path] = ""
				}
				switch {
				case ch.Index == '!':
					files[strings.TrimSuffix(ch.Path, "/")] = 'I'
					if includeIgnored {
						repoIgnored = append(repoIgnored, ch)
					}
					continue
				case files[ch.Path] == 'D' && ch.Index == '?':
					files[ch.Path] = 'M'
				default:
					files[ch.Path] = ch.Status()
				}
				// An embedded repository appears as one untracked directory
				// in its parent; its files are the embedded one's changes.
				if ch.Index != '?' || !slices.Contains(repos, filepath.Join(repo, filepath.FromSlash(ch.Path))) {
					rows = append(rows, ch)
				}
			}
			snapshot.changes = commitListChanges(rows)
			snapshot.ignored = repoIgnored
			repositories[repo] = snapshot
			changes = append(changes, snapshot.changes...)
			if includeIgnored {
				ignored = append(ignored, repoIgnored...)
			}
			if counting && len(rows) > 0 {
				for name, stat := range git.LineCounts(ctx, repo, snapshot.head) {
					counts[filepath.Join(repo, filepath.FromSlash(name))] = stat
				}
			}
		}

		if err == nil {
			head = repositories[r].head
			if head != previousHead && head != "" {
				if first, recent, logErr := git.RecentCommitMessages(ctx, r, head, 20); logErr == nil {
					headMessage = first
					for _, msg := range recent {
						if !slices.Contains(messages, msg) {
							messages = append(messages, msg)
						}
					}
				}
			}
			refs, refsErr = git.Refs(ctx, r)
			op = git.OperationState(ctx, r)
		}
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			a.git.loading = false
			a.git.lastIgnoredMode = includeIgnored
			a.git.detected, a.git.roots = detected, roots
			if a.git.requestedRoot != wanted {
				a.git.pending = false
				a.refreshGit()
				return
			}
			if wanted != "" && !slices.Contains(roots, wanted) {
				a.git.requestedRoot = ""
				a.git.included = nil
				a.git.blocks = nil
				a.git.message = ""
			}
			if r != "" {
				a.git.requestedRoot = r
			}
			if refsErr == nil {
				a.git.refs = refs
			}
			if head != previousHead {
				if a.git.amendFilled && a.git.message == a.git.headMessage {
					a.git.message = ""
				}
				a.git.amend, a.git.amendFilled = false, false
				a.git.headMessage = headMessage
				a.git.messageHistory = messages
			}
			a.git.syncInclusion(changes)
			if op != a.git.op || shallow != a.git.shallow {
				defer a.host.RefreshMenu() // the Git menu shows active operations and Unshallow
			}
			a.git.root, a.git.branch, a.git.changes, a.git.head, a.git.op = r, b, changes, head, op
			a.git.shallow, a.git.unfetchedIncoming = shallow, unfetchedIncoming
			a.git.ignored = ignored
			a.git.upstream, a.git.upstreamGone, a.git.ahead, a.git.behind = upstream, upstreamGone, ahead, behind
			if counting || len(changes) == 0 {
				a.git.counts = counts
			}
			if err == nil {
				a.git.web, a.git.remotes = web, remotes
			}
			a.git.repositories = repositories
			for _, d := range a.docs {
				if d.buf != nil {
					a.loadGitBase(d)
				}
			}
			a.git.err = ""
			if err != nil {
				a.git.err = err.Error()
			}
			if len(a.git.pendingTabs) > 0 {
				a.loadPendingTabs(err == nil)
			}
			if a.git.pending {
				a.git.pending = false
				a.startGitRefresh()
			}
			a.maybeFetchGit(time.Now())
		})
	}()
}

// Compare with the file's own worktree, including unsaved buffer edits.
func (a *App) loadGitBase(d *doc) {
	root, status := a.treeGitStatus(d.path)
	var key gitBaseRevision
	if root != "" && !d.untitled && status != 'U' && status != 'I' {
		repo := a.git.repositories[root]
		name := workspace.RelPath(root, workspace.DocPath(a.realRoot, a.root, d.path))
		if original, ok := repo.basePaths[name]; ok {
			name = original
		}
		key = gitBaseRevision{root, repo.head, name}
	}
	if d.gitBaseKey == key {
		return
	}
	d.gitBaseKey = key
	d.gitBaseSeq++
	if key.root == "" || key.path == "" || key.head == "" {
		var base *editor.Buffer
		if key.root != "" && key.path == "" {
			base = editor.NewBuffer("")
		}
		a.setGitBase(d, base)
		return
	}
	ctx, gen, seq := a.wsCtx, a.gen, d.gitBaseSeq
	go func() {
		data, err := git.Blob(ctx, key.root, key.head, key.path)
		var base *editor.Buffer
		if err == nil && len(data) <= workspace.PlainLimit && workspace.Classify(data) == workspace.Text {
			base = editor.NewBuffer(strings.TrimPrefix(string(data), "\ufeff"))
		}
		a.post.Post(func() {
			if a.gen != gen || a.docs[d.path] != d || d.gitBaseSeq != seq {
				return
			}
			if err != nil {
				d.gitBaseKey = gitBaseRevision{}
			}
			a.setGitBase(d, base)
		})
	}()
}

type gitBaseRevision struct{ root, head, path string }

// diffBase is what an editor of d compares its text with for its change
// bars: the text itself until the base is read, which marks nothing but
// keeps the bars' room in the gutter so the numbers do not move.
func diffBase(d *doc) *editor.Buffer {
	if d.gitBase != nil {
		return d.gitBase
	}
	return d.buf
}

func (a *App) setGitBase(d *doc, base *editor.Buffer) {
	d.gitBase = base
	d.gitChanges = nil
	if base != nil {
		d.gitChanges = &editor.DiffState{Old: base, New: d.buf}
	}
	for _, g := range a.groups() {
		if st := g.eds[d.path]; st != nil {
			st.DiffBase = diffBase(d)
			st.Refresh()
		}
	}
	if a.git.peek != nil && a.git.peek.doc == d {
		a.git.peek = nil
	}
}

// peekTheme is the editor theme of a change marker's old lines, on the
// background IntelliJ gives its fragments: the caret row's color.
func (a *App) peekTheme() *editor.Theme {
	t := *a.edTheme
	t.Background = t.ActiveLine
	return &t
}

func (a *App) showGitPeek(g *group, d *doc, st *editor.State, line int) {
	if d.gitBase != nil {
		diff := &editor.DiffState{Old: d.gitBase, New: d.buf, Layout: editor.DiffUnified, Theme: a.edTheme, FitContent: true}
		a.applyDiffPrefs(diff)
		for i, h := range diff.Hunks() {
			if line >= h.NewStart && line < max(h.NewEnd, h.NewStart+1) || h.NewStart >= d.buf.LineCount() && line == d.buf.LineCount()-1 {
				a.choices = nil
				diff.GoToHunk(i)
				var original *editor.State
				if h.OldEnd > h.OldStart {
					first := diff.Old.Offset(editor.Pos{Line: h.OldStart})
					last := diff.Old.Offset(editor.Pos{Line: h.OldEnd - 1, Col: len(diff.Old.Line(h.OldEnd - 1))})
					buf := editor.NewBuffer(diff.Old.Slice(first, last))
					buf.SetLanguage(d.buf.Language())
					original = &editor.State{Buffer: buf, ReadOnly: true, Theme: a.peekTheme(), Font: st.Font, LineHeight: st.LineHeight, TabSize: st.TabSize, LineNumbers: editor.LineNumbersOff, NoFolding: true, NoIndentGuides: true, NoActiveLine: true, NoScrollbars: true, NoPointerHover: true}
				}
				a.git.peek = &gitPeek{doc: d, group: g, line: line, diff: diff, index: i, version: d.buf.Version(), original: original}
				a.git.peek.scrollY = float32(diffHunkOffset(st, diff, i))
				return
			}
		}
	}
	a.git.peek = nil
	start := d.buf.Offset(editor.Pos{Line: line})
	end := d.buf.Len()
	if line+1 < d.buf.LineCount() {
		end = d.buf.Offset(editor.Pos{Line: line + 1})
	}
	st.Select(start, end)
}

// commitBatch is one repository's part of a commit: IntelliJ commits the
// changes of each repository included, with the same message.
type commitBatch struct {
	root, label string
	changes     []git.Change
}

// commitBatches splits changes by repository, in their order; an amend
// with no changes amends the current repository's commit.
func (a *App) commitBatches(changes []git.Change) []commitBatch {
	var batches []commitBatch
	for _, ch := range changes {
		i := slices.IndexFunc(batches, func(b commitBatch) bool { return b.root == ch.Root })
		if i < 0 {
			i = len(batches)
			batches = append(batches, commitBatch{root: ch.Root, label: a.repoLabel(ch.Root)})
		}
		batches[i].changes = append(batches[i].changes, ch)
	}
	if len(batches) == 0 && a.git.root != "" {
		batches = append(batches, commitBatch{root: a.git.root, label: a.repoLabel(a.git.root)})
	}
	return batches
}

func (a *App) commitSelected(pushAfter bool, args []string) {
	if a.git.busy || a.git.root == "" || !a.saveNamedFiles() {
		return
	}
	a.git.busy, a.git.commitError = true, ""
	ctx, gen := a.wsCtx, a.gen
	batches := a.commitBatches(a.git.includedChanges())
	whitespace, goFormat := a.git.checkWhitespace, a.git.checkGoFormat
	go func() {
		var err error
		var committed []git.Change
		for _, b := range batches {
			if err = git.CommitSelected(ctx, b.root, b.changes, whitespace, goFormat, args); err != nil {
				if len(batches) > 1 {
					err = fmt.Errorf("%s: %w", b.label, err)
				}
				break
			}
			committed = append(committed, b.changes...)
		}
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			a.git.busy = false
			a.git.diffSeq++
			for _, ch := range committed {
				if ch.Blocks.Mask != "" {
					delete(a.git.blocks, changeID(ch))
					a.git.included[changeID(ch)] = false
				}
			}
			if err != nil {
				a.git.commitError = err.Error()
				a.notify(locales.MsgGit()+err.Error(), true)
			} else {
				a.git.message, a.git.commitAuthor = "", ""
				a.git.amend, a.git.amendFilled = false, false
				a.notify(locales.CommittedSelection(), false)
				if pushAfter {
					if len(batches) == 1 {
						a.openPush(batches[0].root)
					} else {
						a.reviewPush()
					}
				}
			}
			a.refreshGit()
		})
	}()
}

// commitDiff is the diff a commit of changes makes, each repository's in
// turn, as their commits will.
func commitDiff(ctx context.Context, batches []commitBatch, amend bool) (string, error) {
	var b strings.Builder
	for _, batch := range batches {
		patch, err := git.CommitDiff(ctx, batch.root, batch.changes, amend)
		if err != nil {
			return "", err
		}
		b.WriteString(patch)
	}
	return b.String(), nil
}

func (a *App) openGitFile(ch git.Change) {
	path := filepath.Join(ch.Root, filepath.FromSlash(ch.Path))
	a.term.maximized = noToolWin
	a.git.diffSeq++
	a.userOpen(path)
}

func (a *App) discardGitChanges(changes []git.Change) {
	if a.git.busy || len(changes) == 0 || a.actionConfirm != nil {
		return
	}
	gen, ctx := a.gen, a.wsCtx
	ready := func() bool {
		for _, ch := range changes {
			if ch.Status() == '!' {
				return false
			}
			for _, name := range []string{ch.Path, ch.OldPath} {
				if name == "" {
					continue
				}
				path := workspace.DocPath(a.root, a.realRoot, filepath.Join(ch.Root, filepath.FromSlash(name)))
				if d := a.docs[path]; d != nil && d.buf != nil && d.buf.Modified() {
					a.note(locales.MsgSaveOrCloseTheFileSUnsavedEdits(), true)
					return false
				}
			}
		}
		return true
	}
	if !ready() {
		return
	}
	message, detail := locales.DiscardFilesQuestion(len(changes)), locales.DiscardDetail()
	if len(changes) == 1 {
		ch := changes[0]
		message = locales.DiscardFileQuestion(ch.Path)
		if ch.Index == '?' {
			message, detail = locales.TrashUntrackedQuestion(ch.Path), locales.TrashRecoveryDetail()
		} else if ch.Index == 'A' || ch.Index == 'C' {
			detail = locales.RollbackAddedDetail()
		}
	}
	q := &confirmation{message: message, detail: detail}
	q.actions = []action{
		{locales.DiscardChanges(), func() {
			if a.actionConfirm != q || a.git.busy {
				return
			}
			a.actionConfirm = nil
			if !ready() {
				return
			}
			a.git.busy = true
			trash := a.host.TrashItem
			go func() {
				var err error
				var applied []git.Change
				for _, ch := range changes {
					if ch.Index == '?' {
						err = trash(filepath.Join(ch.Root, filepath.FromSlash(ch.Path)))
					} else {
						err = git.DiscardTrackedChange(ctx, ch.Root, ch)
					}
					if err != nil {
						break
					}
					applied = append(applied, ch)
				}
				a.post.Post(func() {
					if a.gen != gen {
						return
					}
					a.git.busy = false
					for _, ch := range applied {
						for _, name := range []string{ch.Path, ch.OldPath} {
							if name == "" {
								continue
							}
							path := workspace.DocPath(a.root, a.realRoot, filepath.Join(ch.Root, filepath.FromSlash(name)))
							if ch.Index == '?' {
								a.removed(path)
							} else if d := a.docs[path]; d != nil {
								a.reloadDoc(d)
							}
							a.refreshDir(filepath.Dir(path))
						}
					}
					if len(applied) > 0 {
						a.git.diffSeq++
						a.quick.files = nil
						a.filter.forQuery = ""
					}
					if err != nil {
						a.note(locales.MsgCouldNotDiscardGitChanges()+err.Error(), true)
					}
					a.refreshGit()
				})
			}()
		}},
		{locales.Cancel(), func() { a.actionConfirm = nil }},
	}
	a.actionConfirm = q
}

func gitChangeKey(path string) string {
	return "file\x00" + path
}

func (g *gitState) selectChange(key string, mods ui.Modifiers) {
	g.treeCursor = key
	if mods&ui.Shift != 0 && g.selectionAnchor != "" {
		keys := g.rows.order
		start, end := -1, -1
		for i, item := range keys {
			if item == g.selectionAnchor {
				start = i
			}
			if item == key {
				end = i
			}
		}
		if start >= 0 && end >= 0 {
			if mods&(ui.Cmd|ui.Ctrl) == 0 {
				g.selected = make(map[string]bool)
			}
			if g.selected == nil {
				g.selected = make(map[string]bool)
			}
			if start > end {
				start, end = end, start
			}
			for _, item := range keys[start : end+1] {
				g.selected[item] = true
			}
			return
		}
	}
	if mods&(ui.Cmd|ui.Ctrl) == 0 {
		g.selected = make(map[string]bool)
	}
	if g.selected == nil {
		g.selected = make(map[string]bool)
	}
	if mods&(ui.Cmd|ui.Ctrl) != 0 && g.selected[key] {
		delete(g.selected, key)
	} else {
		g.selected[key] = true
	}
	g.selectionAnchor = key
}

func (a *App) showGitDiff(ch git.Change, staged bool) {
	a.showGitDiffIn(ch, staged, a.focus, sideNone, len(a.focus.order), false)
}

func (a *App) showGitDiffIn(ch git.Change, staged bool, target *group, placement side, at int, preview bool) {
	if ch.Status() == '!' {
		a.openMergeAt(ch.Root, ch.Path)
		return
	}
	if ch.Root == "" || (!staged && !a.saveNamedFiles()) {
		return
	}
	a.term.maximized = noToolWin
	a.git.peek = nil
	a.git.diffSeq++
	seq, gen, root, ctx := a.git.diffSeq, a.gen, ch.Root, a.wsCtx
	go func() {
		oldPath := ch.OldPath
		if ch.Index == 'C' || ch.Work == 'C' {
			oldPath = ""
		}
		out, err := git.ChangeDiff(ctx, root, ch.Path, oldPath, staged)
		patches, parseErr := editor.ParsePatch(string(out))
		a.post.Post(func() {
			if a.gen != gen || a.git.diffSeq != seq || a.layout.find(target) == nil {
				return
			}
			if err != nil {
				a.note(locales.MsgGitDiff()+err.Error(), true)
				return
			}
			if parseErr != nil || len(patches) == 0 || patches[0].Binary {
				a.note(locales.MsgNoTextDiffAvailableFor()+ch.Path, true)
				return
			}
			v := a.newGitDiffTab(patches[0], ch.Path, staged)
			v.root, v.digest, v.oldPath = root, git.PatchDigest(out), oldPath
			key := a.repoTabKey(root, diffTab(ch.Path, staged))
			if placement != sideNone {
				target = a.splitBeside(target, placement)
				at = 0
			}
			if target.diffs == nil {
				target.diffs = map[string]*gitDiffTab{}
			}
			target.diffs[key] = v
			if !target.has(key) {
				old := target.preview
				oldDiff := target.diffs[old]
				replace := preview && oldDiff != nil && !oldDiff.page() && oldDiff.rev == ""
				if replace {
					at = slices.Index(target.order, old)
				}
				target.addTab(key, at)
				if replace {
					a.closeTab(target, old)
				}
				if preview {
					target.preview = key
				}
			} else if !preview && target.preview == key {
				target.preview = ""
			}
			a.activateIn(target, key)
		})
	}()
}

func (a *App) gitNavigator() {
	a.commitHeading()
	on(a, func() int {
		switch {
		case a.git.root == "":
			return 0
		case a.git.stashTab:
			return 1
		}
		return 2
	}, func(mode int) {
		switch mode {
		case 0:
			a.live(func() {
				msg := "Looking for a Git repository…"
				if a.git.err != "" {
					msg = "No Git repository found, or Git is unavailable."
				}
				ui.Text(msg).Style(s.TextColor(theme.Of().Muted), s.Padding(12, 10)).Tooltip(a.git.err)
			})
		case 1:
			a.stashView()
		default:
			a.commitPanel()
		}
	})
}

// commitPanel is the Commit tab: its toolbar, the changes, and the
// commit message below them.
func (a *App) commitPanel() {
	a.commitToolbar()
	a.live(a.repoOpBanner)
	if a.git.commitSplit == 0 {
		a.git.commitSplit = 70
	}
	panel := widget.SplitPanes(ui.SplitVerticalPercent, bind(a, &a.git.commitSplit, a.saveConfigSoon),
		func() { ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(a.changeTree) },
		a.commitBar)
	panel.Style(s.Grow(1), s.Width(s.Fill))
	panel.OnShortcut(ui.Cmd, ui.KeyEnter, a.do(func() {
		if a.canCommit(len(a.git.includedChanges())) {
			a.submitCommit(false)
		}
	}))
}

// changeTree is the Commit tab's changes, by section, repository and
// folder, as IntelliJ's.
func (a *App) changeTree() {
	tree := ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Focusable().Ref(&a.git.treeHandle)
	a.changeTreeShortcuts(tree)
	a.sync(func() {
		if a.git.refocusTree {
			a.git.treeHandle.Focus()
			a.git.refocusTree = false
		}
	})
	tree.Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(0, 0, 6, 0)).Children(func() {
			a.live(a.changeTreeRows)
		})
	})
}

// changeTreeRows makes the change tree's rows, and keeps them in
// a.git.rows for the keys and the toolbar.
func (a *App) changeTreeRows() {
	var conflicts, tracked, untracked []git.Change
	for _, ch := range a.git.changes {
		if ch.Status() == '!' {
			conflicts = append(conflicts, ch)
			continue
		}
		if ch.Index == '?' {
			untracked = append(untracked, ch)
			continue
		}
		tracked = append(tracked, ch)
	}
	a.git.nextRows.order = a.git.nextRows.order[:0]
	if a.git.nextRows.byKey == nil {
		a.git.nextRows.byKey = make(map[string]changeTreeRow)
	}
	clear(a.git.nextRows.byKey)
	if len(a.git.changes) == 0 {
		ui.Text(locales.MsgNoChanges()).Style(s.TextColor(theme.Of().Muted), s.SingleLine(true), s.Ellipsis("…"), s.Width(s.Fill), s.Padding(4, 16, 8, 16))
	}
	a.commitFilesSection(locales.MergeSection(), conflicts)
	a.commitFilesSection(locales.CommitModified(), tracked)
	a.commitFilesSection(locales.CommitUnversioned(), untracked)
	if a.git.showIgnored && len(a.git.ignored) > 0 {
		a.gitSection(locales.CommitIgnoredFiles(), len(a.git.ignored))
		for _, ch := range a.git.ignored {
			name := ch.Path
			if len(a.git.roots) > 1 {
				name = a.repoLabel(ch.Root) + "/" + name
			}
			ui.Text(name).Style(s.SingleLine(true), s.TextColor(theme.Of().GitIgnored), s.Padding(2, 16)).TooltipTruncated()
		}
	}
	a.git.rows, a.git.nextRows = a.git.nextRows, a.git.rows
	for key := range a.git.selected {
		if _, ok := a.git.rows.byKey[key]; !ok {
			delete(a.git.selected, key)
		}
	}
}

func (a *App) gitSection(name string, count int) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(9, 16, 4, 16), s.Gap(6), s.Align(s.Center)).Children(func() {
		ui.Text(name).Style(s.FontWeight(s.Bold), s.TextColor(theme.Of().Muted))
		ui.Text(fmt.Sprint(count)).Style(s.TextColor(theme.Of().Dim))
	})
}

func (a *App) gitRow(ch git.Change, depth int, parent string) {
	key := gitChangeKey(changeID(ch))
	a.git.addTreeRow(key, changeTreeRow{files: []git.Change{ch}, parent: parent, root: ch.Root})
	status := ch.Status()
	pal := theme.Of()
	nameColor := pal.GitFileColor(status)
	indent := float32(sidebarInset + 16*(depth+1))
	container := ui.Row().Style(s.Width(s.Fill), s.Padding(1, 8, 1, indent), s.Gap(2), s.Radius(4), s.Align(s.Center), s.Hover(s.Background(pal.Pill)))
	a.git.revealChange(key, container)
	hovered := ui.NewSignal(false)
	container.OnHover(hovered.Set)
	if a.git.selected[key] || len(a.git.selected) == 0 && a.focus.active == a.repoTabKey(ch.Root, diffTab(ch.Path, false)) {
		container.Style(s.Background(a.git.selectionColor))
		nameColor = pal.Text
	}
	container.Children(func() {
		a.inclusionCheckbox(key, ch.Path, []git.Change{ch})
		openLabel := locales.CommitOpenDiff()
		if status == '!' {
			openLabel = locales.MergeTitle()
		}
		row := ui.ButtonBase().Label(openLabel+" "+ch.Path).TooltipTruncated().Style(s.Grow(1), s.Padding(4, 4), s.Radius(4))
		row.Drag(&tabDrag{change: &ch})
		row.Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				glyph.File(filepath.Base(ch.Path), 15)
				ui.Text(filepath.Base(ch.Path)).Style(s.TextColor(nameColor), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Shrink(1))
				dir := filepath.Dir(ch.Path)
				if dir != "." && !a.git.groupByDirectory {
					// The folder gives way before the name, as IntelliJ's.
					ui.Text(filepath.ToSlash(dir)).Style(s.TextColor(theme.Of().Dim), s.SingleLine(true), s.Ellipsis("…"), s.MinWidth(0), s.Basis(0), s.Grow(1))
				}
			})
		})
		row.OnClick(a.do(func() {
			mods := ui.Current().Modifiers()
			a.git.selectChange(key, mods)
			a.git.treeHandle.Focus()
			if mods&(ui.Cmd|ui.Ctrl|ui.Shift) == 0 {
				a.showGitDiffIn(ch, false, a.focus, sideNone, len(a.focus.order), true)
			}
		}))
		discard := func() {
			a.git.selectContextRow(key)
			a.discardGitChanges(a.git.selectedFiles())
		}
		canOpen := ch.Work != 'D' && !(ch.Index == 'D' && ch.Work == ' ')
		container.ContextMenu(func(m *ui.Menu) {
			a.git.selectContextRow(key)
			a.touch()
			m.Item(openLabel).OnClick(a.do(func() {
				a.showGitDiff(ch, false)
			}))
			m.Item(locales.MsgOpenFile()).Disabled(!canOpen).OnClick(a.do(func() {
				a.openGitFile(ch)
			}))
			m.Separator()
			a.inclusionMenu(m)
			a.changeDeleteMenu(m)
			if status != '!' {
				m.Item(locales.DiscardChanges()).Disabled(a.git.busy).OnClick(a.do(func() {
					discard()
				}))
			}
		})
		ui.Show(hovered.Get, func() {
			if canOpen {
				widget.GlyphButton(glyph.GitOpen, "Open file "+ch.Path, "Open File", false, false).OnClick(a.do(func() { a.openGitFile(ch) }))
			}
			if status != '!' {
				widget.GlyphButton(glyph.GitDiscard, "Discard changes "+ch.Path, "Discard Changes", false, a.git.busy).OnClick(a.do(discard))
			}
		}, func() { a.lineCounts(ch) })
	})
}

// lineCounts shows the lines a change adds and deletes, as Peek's list.
func (a *App) lineCounts(ch git.Change) {
	f, ok := a.git.counts[changeID(ch)]
	if !ok || f.Added < 0 {
		return
	}
	ui.Row().Style(s.Align(s.Stretch), s.Gap(4), s.NoShrink(true)).Children(func() {
		if f.Added > 0 {
			ui.Textf("+%d", f.Added).Style(s.TextColor(a.edTheme.Added), s.SingleLine(true))
		}
		if f.Deleted > 0 {
			ui.Textf("−%d", f.Deleted).Style(s.TextColor(a.edTheme.Deleted), s.SingleLine(true))
		}
	})
}

// hasMergeConflict reports whether the current repository has unresolved
// conflicts, and anyMergeConflict whether any repository has.
func (a *App) hasMergeConflict() bool {
	return slices.ContainsFunc(a.git.changes, func(c git.Change) bool { return c.Status() == '!' && c.Root == a.git.root })
}

func (a *App) anyMergeConflict() bool {
	return slices.ContainsFunc(a.git.changes, func(c git.Change) bool { return c.Status() == '!' })
}

func (a *App) showMergeConflicts() {
	a.showCommitNavigator()
	a.git.toggleFolder(locales.MergeSection(), false)
}

func (a *App) continueGitOp() {
	op := a.git.op
	if op == git.OpNormal || a.hasMergeConflict() {
		return
	}
	root, ctx := a.git.root, a.wsCtx
	a.runBranchJob("Continued "+op.Label()+".", func() error { return git.ContinueOperation(ctx, root) })
}

func (a *App) skipGitOp() {
	op := a.git.op
	if !op.CanSkip() {
		return
	}
	root, ctx := a.git.root, a.wsCtx
	a.runBranchJob("Skipped step in "+op.Label()+".", func() error { return git.SkipOperation(ctx, root) })
}

func (a *App) abortGitOp() {
	op := a.git.op
	if op == git.OpNormal || a.git.busy || a.actionConfirm != nil {
		return
	}
	root, ctx := a.git.root, a.wsCtx
	label := op.Label()
	a.actionConfirm = &confirmation{
		title:   label + " in Progress",
		message: "Abort the in-progress " + strings.ToLower(label) + "?",
		actions: []action{
			{"Abort " + label, func() {
				a.actionConfirm = nil
				a.runBranchJob("Aborted "+label+".", func() error { return git.AbortOperation(ctx, root) })
			}},
			{locales.Cancel(), func() { a.actionConfirm = nil }},
		},
	}
}

func (a *App) repoOpBanner() {
	if a.git.op == git.OpNormal {
		return
	}
	pal := theme.Of()
	hasConflicts := a.hasMergeConflict()
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, sidebarInset), s.Gap(6), s.Background(pal.Pill), s.BorderColor(pal.Hairline), s.BorderWidth(0, 0, 1, 0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
			glyph.Draw(glyph.Git, 13, s.Palette.Accent)
			ui.Textf(locales.GitInProgress(), a.git.op.Label()).Style(s.FontWeight(s.Bold), s.FontSize(widget.FontSize(12)))
			ui.Box().Style(s.Grow(1))
		})
		ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Gap(4), s.Wrap(true)).Children(func() {
			if hasConflicts {
				ui.Button(locales.GitResolve()).OnClick(a.do(a.showMergeConflicts))
			}
			ui.Button(locales.GitContinue()).Disabled(a.git.busy || hasConflicts).OnClick(a.do(a.continueGitOp))
			if a.git.op.CanSkip() {
				ui.Button(locales.GitSkip()).Disabled(a.git.busy).OnClick(a.do(a.skipGitOp))
			}
			ui.Button(locales.GitAbort()).Disabled(a.git.busy).OnClick(a.do(a.abortGitOp))
		})
	})
}

func (a *App) canCommit(included int) bool {
	if a.anyMergeConflict() {
		return false
	}
	message := strings.TrimSpace(a.git.message)
	return !a.git.busy && !a.git.loading && (included > 0 && message != "" || a.git.amend && a.git.head != "" && (included > 0 || message != "" && message != strings.TrimSpace(a.git.headMessage)))
}

func (a *App) submitCommit(push bool) {
	message := strings.TrimSpace(a.git.message)
	args := []string{"commit"}
	if author := strings.TrimSpace(a.git.commitAuthor); author != "" {
		args = append(args, "--author", author)
	}
	if a.git.signOff {
		args = append(args, "--signoff")
	}
	if a.git.amend {
		args = append(args, "--amend")
	}
	if message == "" {
		args = append(args, "--no-edit")
	} else {
		args = append(args, "-m", a.git.message)
	}
	a.commitSelected(push, args)
}

func (a *App) commitBar() {
	included := func() int { return len(a.git.includedChanges()) }
	can := a.flag(func() bool { return a.canCommit(included()) })
	busy := a.flag(func() bool { return a.git.busy })
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(6, sidebarInset), s.Gap(5)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(3)).Children(func() {
			amend := bind(a, &a.git.amend, func() {
				if a.git.amend && a.git.message == "" {
					a.git.message = a.git.headMessage
					a.git.amendFilled = true
				} else if !a.git.amend {
					if a.git.amendFilled && a.git.message == a.git.headMessage {
						a.git.message = ""
					}
					a.git.amendFilled = false
				}
			})
			ui.Checkbox(amend, locales.CommitAmend()).Disabled(a.flag(func() bool { return a.git.head == "" || a.git.busy }))
			a.commitMessageActions(included)
		})
		a.when(func() bool { return a.git.commitError != "" }, func() {
			a.live(func() {
				ui.Text(a.git.commitError).Style(s.MaxLines(2), s.TextColor(theme.Of().Err)).Tooltip(a.git.commitError)
			})
		})
		// mygo wraps a text area's placeholder; IntelliJ's stays on one line
		// and ends in an ellipsis, so the hint is drawn over the empty area
		// and lets the pointer through.
		ui.Column().Style(s.Grow(1), s.MinHeight(20), s.Width(s.Fill)).Children(func() {
			const padX, padY = 10, 6
			ui.TextArea(bind(a, &a.git.message, nil)).Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(20), s.Padding(padY, padX)).Label(locales.MsgCommitMessage()).Disabled(busy)
			a.when(func() bool { return a.git.message == "" }, func() {
				ui.Text(locales.MsgCommitMessage()).Style(s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Ellipsis("…"), s.Position(s.Absolute), s.Left(padX+1), s.Right(padX+1), s.Top(padY+1)).HitTest(func(x, y float32, r ui.Rect) bool { return false })
			})
		})
		// As IntelliJ's, the buttons keep one line and a narrow window cuts them off.
		ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Gap(4), s.Overflow(s.Clip)).Children(func() {
			ui.PrimaryButton(locales.MsgCommit()).Label(locales.CommitIncludedAction()).Tooltip(locales.MsgCommit() + " (" + widget.ShortcutLabel("Enter") + ")").Disabled(func() bool { return !can() }).Style(s.NoShrink(true)).OnClick(a.do(func() { a.submitCommit(false) }))
			ui.Button(locales.CommitAndPush()).Disabled(func() bool { return !can() }).Style(s.NoShrink(true)).OnClick(a.do(func() { a.submitCommit(true) }))
			ui.Box().Style(s.Grow(1))
			a.commitOptionsButton()
		})
	})
}

// selectionColor is the change tree's selection: blue while it has the
// keyboard, gray when it has not, as IntelliJ's lists.
func (g *gitState) selectionColor() s.Color {
	if g.treeHandle.FocusWithin() {
		return theme.Of().ListSelection
	}
	return theme.Of().ListSelectionInactive
}
