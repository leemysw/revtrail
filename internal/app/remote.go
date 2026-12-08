// INPUT: git 的 fetch / pull / 更新摘要。
// OUTPUT: 同步（各仓库并行，后台拉取不占用 Git、每 20 分钟一次，按 IntelliJ）、Update Project、拉取后的通知与跳转到日志。
// POS: 与远端同步的界面层。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"revtrail/internal/git"
	"revtrail/locales"
)

// Fetch, Pull and Push, as Xcode's Source Control menu, and how far the
// branch is from the one it tracks, as Peek counts incoming commits.

// gitFetchInterval is IntelliJ's git.update.incoming.info.time.
const gitFetchInterval = 20 * time.Minute

func (a *App) maybeFetchGit(now time.Time) {
	mode := a.cfg.IncomingCheckMode()
	if !a.git.autoFetch || mode == "none" || a.background || a.git.busy || a.git.autoFetching || a.git.loading || !a.hasRemote() ||
		!a.git.lastFetch.IsZero() && now.Sub(a.git.lastFetch) < gitFetchInterval {
		return
	}
	if mode == "ls-remote" {
		a.runLSRemoteCheck()
		return
	}
	tagsMode := a.cfg.FetchTagsMode()
	a.runSyncGit(locales.GitFetching(), nil, true, false, func(ctx context.Context, root string) error {
		_, err := git.FetchWithOptions(ctx, root, git.FetchOptions{TagsMode: tagsMode})
		return err
	})
}

// runLSRemoteCheck mirrors IntelliJ's LS_REMOTE incoming-commit strategy: it
// asks remotes for tracked branch tips via git ls-remote without downloading
// packfiles or touching .git/FETCH_HEAD.
func (a *App) runLSRemoteCheck() {
	if a.git.root == "" || a.git.busy || a.git.autoFetching {
		return
	}
	type target struct {
		root     string
		upstream string
		remote   string
		branch   string
	}
	var targets []target
	for _, r := range a.syncRoots() {
		up := a.git.repositories[r].upstream
		if r == a.git.root && up == "" {
			up = a.git.upstream
		}
		remote, branch, ok := strings.Cut(up, "/")
		if !ok || remote == "" || branch == "" {
			continue
		}
		targets = append(targets, target{root: r, upstream: up, remote: remote, branch: branch})
	}
	if len(targets) == 0 {
		return
	}
	a.git.autoFetching = true
	a.git.lastFetch = time.Now()
	ctx, gen := a.wsCtx, a.gen
	go func() {
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		changed := make(map[string]bool, len(targets))
		var mu sync.Mutex
		slots := make(chan struct{}, max(1, min(runtime.NumCPU(), 4)))
		var wg sync.WaitGroup
		for _, t := range targets {
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				heads, err := git.LSRemoteHeads(ctx, t.root, t.remote, t.branch)
				if err != nil {
					return
				}
				remoteHash := heads["refs/heads/"+t.branch]
				if remoteHash == "" {
					return
				}
				localHash := git.RefHash(ctx, t.root, "refs/remotes/"+t.upstream)
				if localHash != "" && remoteHash != localHash {
					mu.Lock()
					changed[t.root] = true
					mu.Unlock()
				}
			})
		}
		wg.Wait()
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			a.git.autoFetching = false
			for _, t := range targets {
				if snap, ok := a.git.repositories[t.root]; ok {
					snap.unfetchedRemote = changed[t.root]
					a.git.repositories[t.root] = snap
				}
			}
			a.git.unfetchedIncoming = changed[a.git.root]
			if next := a.git.afterFetch; next != nil {
				a.git.afterFetch = nil
				a.git.busy, a.git.syncing = false, ""
				next()
			}
		})
	}()
}

// syncRoots are the repositories a fetch or update covers: every root,
// or the current one alone outside a multi-root workspace.
func (a *App) syncRoots() []string {
	if len(a.git.roots) > 1 {
		return slices.Clone(a.git.roots)
	}
	return []string{a.git.root}
}

// fetchableRoots drops repositories without configured remotes so multi-root
// workspaces with local-only repos do not fail or spawn futile fetch calls.
func (a *App) fetchableRoots() []string {
	all := a.syncRoots()
	if len(all) <= 1 {
		return all
	}
	var out []string
	for _, r := range all {
		snap, ok := a.git.repositories[r]
		if !ok || !snap.configLoaded || len(snap.remotes) > 0 || snap.upstream != "" {
			out = append(out, r)
		}
	}
	return out
}

// runSyncGit runs op in every root, and done on the UI thread when all
// succeeded.
func (a *App) runSyncGit(doing string, done func(), background, refreshFiles bool, op func(context.Context, string) error) {
	if a.git.root == "" || (!background && !a.saveNamedFiles()) {
		return
	}
	if a.git.busy || background && a.git.autoFetching {
		return
	}
	if a.git.autoFetching {
		// Two jobs on a remote would race for its refs: what the user asks
		// for runs as soon as the background fetch ends, and the toolbar
		// says so meanwhile.
		a.git.busy, a.git.syncing = true, doing
		a.git.afterFetch = func() { a.runSyncGit(doing, done, false, refreshFiles, op) }
		return
	}
	roots := a.fetchableRoots()
	if len(roots) == 0 {
		return
	}
	// As IntelliJ's background tasks, a fetch of the app's own keeps no
	// other Git action waiting.
	if background {
		a.git.autoFetching = true
	} else {
		a.git.busy, a.git.syncing = true, doing
	}
	a.git.lastFetch = time.Now()
	ctx, gen := a.wsCtx, a.gen
	labels := make([]string, len(roots))
	for i, r := range roots {
		labels[i] = a.repoLabel(r)
	}
	go func() {
		if background {
			var cancel context.CancelFunc
			ctx, cancel = context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
		}
		// As IntelliJ's GitFetchSupportImpl.getMaxThreads: manual syncs run up
		// to twice the cores (max 10), background auto-fetch caps at 4, and
		// credential.helper=store forces serial execution to avoid lock contention.
		errs := make([]error, len(roots))
		maxSlots := min(2*runtime.NumCPU(), 10)
		if background {
			maxSlots = max(1, min(runtime.NumCPU(), 4))
		}
		if len(roots) > 1 {
			for _, r := range roots {
				if git.UsesStoreCredentialHelper(ctx, r) {
					maxSlots = 1
					break
				}
			}
		}
		slots := make(chan struct{}, maxSlots)
		var wg sync.WaitGroup
		for i, root := range roots {
			wg.Go(func() {
				slots <- struct{}{}
				defer func() { <-slots }()
				if err := op(ctx, root); err != nil {
					if len(roots) > 1 {
						err = fmt.Errorf("%s: %w", labels[i], err)
					}
					errs[i] = err
				}
			})
		}
		wg.Wait()
		err := errors.Join(errs...)
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			for _, r := range roots {
				if snap, ok := a.git.repositories[r]; ok && snap.unfetchedRemote {
					snap.unfetchedRemote = false
					a.git.repositories[r] = snap
				}
			}
			a.git.unfetchedIncoming = false
			if background {
				a.git.autoFetching = false
				if err != nil {
					a.logf("git auto-fetch: %v", err)
				}
				if next := a.git.afterFetch; next != nil {
					a.git.afterFetch = nil
					a.git.busy, a.git.syncing = false, ""
					next()
					return
				}
				a.refreshGit()
				return
			}
			a.git.busy, a.git.syncing = false, ""
			if err != nil {
				switch {
				case errors.Is(err, git.ErrConflict):
					a.notify(locales.GitStoppedConflicts(), true)
					if refreshFiles && !a.watching {
						a.refreshAll()
					}
					a.showMergeConflicts()
				default:
					a.noteGitError(err)
				}
			} else {
				done()
				if refreshFiles && !a.watching {
					a.refreshAll()
				}
			}
			a.refreshGit()
		})
	}()
}

func (a *App) gitFetch() {
	if a.git.root != "" && !a.hasRemote() {
		a.notify(locales.GitNoRemotes(), false)
		return
	}
	tagsMode := a.cfg.FetchTagsMode()
	var pruned atomic.Int64
	a.runSyncGit(locales.GitFetching(), func() {
		if n := pruned.Load(); n > 0 {
			a.notify(fmt.Sprintf(locales.GitFetchedPruned(), n), false)
			return
		}
		a.notify(locales.GitFetched(), false)
	}, false, false, func(ctx context.Context, root string) error {
		res, err := git.FetchWithOptions(ctx, root, git.FetchOptions{TagsMode: tagsMode})
		if len(res.Pruned) > 0 {
			pruned.Add(int64(len(res.Pruned)))
		}
		return err
	})
}

func (a *App) gitUnshallow() {
	if a.git.root == "" || !a.git.shallow || a.git.busy {
		return
	}
	root := a.git.root
	a.git.syncing = locales.GitUnshallowing()
	a.startGitJob(gitJob{
		done:  locales.GitUnshallowed(),
		run:   func() error { return git.Unshallow(a.wsCtx, root) },
		after: func() { a.git.syncing = "" },
		handled: func(err error) bool {
			a.git.syncing = ""
			return false
		},
	})
}

// gitPull brings the branch up to its upstream without a merge commit,
// as Peek's one-click pull: one that would need a merge says so.
func (a *App) gitPull() {
	a.gitPullWithMode(a.gitUpdateMode())
}

// gitUpdateMode is how Update Project updates: merge, as IntelliJ's, until
// one is chosen.
func (a *App) gitUpdateMode() string {
	if a.cfg.GitUpdateMode == "" {
		return "merge"
	}
	return a.cfg.GitUpdateMode
}

// tracked are the repositories whose HEAD tracks an existing remote branch to pull.
func (a *App) tracked() []string {
	var roots []string
	for _, r := range a.syncRoots() {
		if r == a.git.root {
			if a.git.upstream != "" && !a.git.upstreamGone {
				roots = append(roots, r)
			}
			continue
		}
		if snap := a.git.repositories[r]; snap.upstream != "" && !snap.upstreamGone {
			roots = append(roots, r)
		}
	}
	return roots
}

// gitPullWithMode is Update Project: each repository whose branch tracks
// one pulls it with mode, and the rest are left as they are.
func (a *App) gitPullWithMode(mode string) {
	tracked := a.tracked()
	if len(tracked) == 0 {
		a.notify(locales.MsgTheBranchTracksNoRemoteBranchToPull(), true)
		return
	}
	// Each root's HEAD before and after, written by the job's goroutine
	// and read once it has posted.
	moved := map[string]string{}
	var commits, files int
	var mu sync.Mutex // the repositories pull at once
	a.runSyncGit(locales.GitPulling(), func() { a.noteUpdate(moved, commits, files) }, false, true, func(ctx context.Context, root string) error {
		if !slices.Contains(tracked, root) {
			return nil
		}
		old := git.Head(ctx, root)
		if err := git.Pull(ctx, root, mode); err != nil {
			return err
		}
		if head := git.Head(ctx, root); head != old && old != "" {
			n, f := git.UpdateSummary(ctx, root, old, head)
			mu.Lock()
			defer mu.Unlock()
			moved[root] = old + ".." + head
			commits, files = commits+n, files+f
		}
		return nil
	})
}

// noteUpdate is IntelliJ's notice after Update Project: how many files
// the update changed in how many commits, with View Commits, which shows
// them in the Git log window.
func (a *App) noteUpdate(moved map[string]string, commits, files int) {
	if len(moved) == 0 {
		a.notify(locales.GitUpToDate(), false)
		return
	}
	label := locales.GitFilesUpdated(files) + " " + locales.GitInCommits(commits)
	a.notify(locales.GitProjectUpdated()+" "+label, false, action{locales.GitViewCommits(), func() { a.viewUpdatedCommits(label, moved) }})
}

func (a *App) viewUpdatedCommits(label string, moved map[string]string) {
	v := &a.git.logWindow
	v.scope.update = &logUpdate{label: label, ranges: moved}
	v.filter = git.LogFilter{}
	a.showGitLogPanel()
}

func (a *App) hasRemote() bool { return len(a.git.remotes) > 0 || len(a.tracked()) > 0 }

func (a *App) reviewUpdate() {
	tracked := a.tracked()
	if a.git.busy || len(tracked) == 0 || a.git.choice != nil {
		return
	}
	subtitle := a.git.branch + " ← " + a.git.upstream
	if len(a.syncRoots()) > 1 {
		subtitle = fmt.Sprintf(locales.GitUpdateRoots(), len(tracked))
	}
	pref := a.gitUpdateMode()
	a.git.choice = &gitChoiceDialog{
		title:       locales.GitUpdateTitle(),
		subtitle:    subtitle,
		groupLabel:  locales.GitUpdateMethod(),
		selected:    pref,
		submitLabel: locales.GitUpdateAction(),
		options: []gitChoiceOption{
			{value: "merge", label: locales.GitUpdateMerge()},
			{value: "rebase", label: locales.GitUpdateRebase()},
			{value: "ff-only", label: locales.GitUpdateFFOnly()},
		},
		submit: func(mode string) {
			if a.cfg.GitUpdateMode != mode {
				a.cfg.GitUpdateMode = mode
				a.saveConfig()
			}
			a.gitPullWithMode(mode)
		},
	}
}
