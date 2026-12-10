// INPUT: git.Branches 与多仓库根。
// OUTPUT: 分支选择器（本地 / 远程 / 标签、按仓库分组）与切换、新建入口。
// POS: IntelliJ Branches 弹窗的界面层；具体 git 操作在 git_actions.go。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/git"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

type branchPicker struct {
	open, loading, flat bool
	query, page, err    string
	repoPage            bool
	repoBranches        map[string][]git.Branch
	rootQuery           string
	rootSel             int
	sel                 int
	list                *ui.ListElement[branchRow, string]
	branches            []git.Branch
	recent, tags        []string
	target              *git.Branch
	folded              map[string]bool
	seq                 uint64
}

// branchRow is a row of the branch picker, keyed by what it shows.
type branchRow struct {
	branchItem
	key string
}

// scrollTo scrolls the picker's list to row i, once it shows.
func (p *branchPicker) scrollTo(i int, align style.Alignment) {
	if p.list != nil {
		p.list.ScrollTo(i, align)
	}
}

type branchItem struct {
	name, group, hint string
	page              string // the popup page it opens
	run               func() // what choosing it does, closing the popup
	repo              string
	common            bool
	sync              bool // Update and Push, which wait for a fetch of the app's own instead
	depth             int
	branch            *git.Branch
	icon              *ui.SVG
	disabled, divider bool
}

func (a *App) openBranchPicker() {
	if a.git.root == "" {
		a.note(locales.MsgThisFolderIsNotInAGitRepository(), true)
		return
	}
	a.projectPicker.open = false
	p := &a.git.picker
	*p = branchPicker{open: true, loading: true, seq: p.seq + 1, flat: p.flat, folded: make(map[string]bool)}
	roots := slices.Clone(a.git.roots)
	seq, gen, ctx, root := p.seq, a.gen, a.wsCtx, a.git.root
	go func() {
		bs, err := git.Branches(ctx, root)
		repoBranches := map[string][]git.Branch{root: bs}
		for _, r := range roots {
			if r != root {
				repoBranches[r], _ = git.Branches(ctx, r)
			}
		}
		recent, tags := git.BranchExtras(ctx, root)
		a.post.Post(func() {
			if gen != a.gen || seq != p.seq {
				return
			}
			p.repoBranches = repoBranches
			p.loading, p.branches, p.recent, p.tags = false, bs, recent, tags
			if err != nil {
				p.err = err.Error()
			}
			p.sel = firstChoosable(a.branchItems())
		})
	}()
}

func (a *App) branchItems() []branchItem {
	p := &a.git.picker
	query := strings.TrimSpace(p.query)
	match := func(s string) bool { return strings.Contains(strings.ToLower(s), strings.ToLower(query)) }
	var items []branchItem
	add := func(it branchItem) {
		if match(it.name) {
			items = append(items, it)
		}
	}
	switch p.page {
	case "revision":
		if query != "" {
			items = append(items, branchItem{name: query, icon: glyph.Git, run: func() { a.checkoutRevision(query, query) }})
		}
		for _, tag := range p.tags {
			if tag != query {
				add(branchItem{name: tag, icon: glyph.Git, run: func() { a.checkoutRevision("refs/tags/"+tag, tag) }})
			}
		}
	case "branch":
		for _, act := range a.branchActions(*p.target) {
			add(branchItem{name: act.label, icon: act.icon, divider: act.divider, run: act.run})
		}
	default:
		if a.anyMergeConflict() {
			add(branchItem{name: locales.MergeTitle() + "…", icon: glyph.Git, run: a.showMergeConflicts})
		}
		if op := a.git.op; op != git.OpNormal {
			add(branchItem{name: locales.GitContinue() + " " + op.Label(), disabled: a.hasMergeConflict(), run: a.continueGitOp})
			if op.CanSkip() {
				add(branchItem{name: locales.GitSkip() + " " + op.Label(), run: a.skipGitOp})
			}
			add(branchItem{name: locales.GitAbort() + " " + op.Label(), run: a.abortGitOp})
		}
		add(branchItem{name: locales.BranchUpdate(), icon: glyph.Pull, hint: widget.KeyLabel("Cmd+", "T"), disabled: len(a.tracked()) == 0, run: a.reviewUpdate, sync: true})
		add(branchItem{name: locales.MsgCommit() + "…", icon: glyph.CommitToolWindow, hint: widget.KeyLabel("Cmd+", "K"), run: a.showCommitNavigator})
		add(branchItem{name: locales.BranchPush(), icon: glyph.Push, hint: widget.KeyLabel("Shift+Cmd+", "K"), run: a.reviewBranchPush, sync: true})
		add(branchItem{name: locales.MenuGitFetch(), icon: glyph.Fetch, disabled: !a.hasRemote(), run: a.gitFetch, sync: true})
		add(branchItem{name: locales.BranchNew(), icon: glyph.Plus, divider: true, hint: widget.KeyLabel("Alt+Cmd+", "N"), run: a.promptNewBranchHere})
		add(branchItem{name: locales.BranchRevision(), page: "revision", disabled: a.git.head == ""})
		add(branchItem{name: locales.GitStashChanges(), divider: true, disabled: len(a.git.changes) == 0, run: a.promptStashChanges})
		add(branchItem{name: locales.GitUnstashChanges(), run: a.openStashesModal})
		if len(a.git.roots) > 1 && !p.repoPage {
			for i, r := range a.git.roots {
				current := ""
				for _, b := range p.repoBranches[r] {
					if b.Current {
						current = b.Name
						break
					}
				}
				if snap, ok := a.git.repositories[r]; ok {
					if tr := branchTracking(snap.ahead, snap.behind, snap.unfetchedRemote); tr != "" {
						current = strings.TrimSpace(current + " " + tr)
					}
				}
				add(branchItem{name: a.repoLabel(r), repo: r, hint: current, divider: i == 0})
				if query != "" {
					for j := range p.repoBranches[r] {
						b := &p.repoBranches[r][j]
						if match(b.Name) {
							items = append(items, branchItem{name: b.Name, branch: b, repo: r, depth: 1, hint: a.repoLabel(r), icon: glyph.Git})
						}
					}
				}
			}
			group := locales.CommonBranches()
			for i := range p.branches {
				if !a.syncBranches() {
					break
				}
				b := &p.branches[i]
				if b.Remote || !match(b.Name) {
					continue
				}
				common := true
				for _, r := range a.git.roots {
					if !slices.ContainsFunc(p.repoBranches[r], func(other git.Branch) bool { return !other.Remote && other.Name == b.Name }) {
						common = false
						break
					}
				}
				if !common {
					continue
				}
				if !slices.ContainsFunc(items, func(it branchItem) bool { return it.group == group }) {
					items = append(items, branchItem{name: group, group: group, divider: true})
				}
				if !p.folded[group] || query != "" {
					items = append(items, branchItem{name: b.Name, branch: b, common: true, depth: 1, icon: glyph.Git})
				}
			}
			break
		}
		recent := map[string]bool{}
		var recentRows, locals, remotes []*git.Branch
		byName := map[string]*git.Branch{}
		for i := range p.branches {
			b := &p.branches[i]
			if !b.Remote {
				byName[b.Name] = b
			}
		}
		for _, name := range append([]string{a.git.branch}, p.recent...) {
			if b := byName[name]; b != nil && !recent[name] && len(recentRows) < 8 {
				recent[name] = true
				recentRows = append(recentRows, b)
			}
		}
		for i := range p.branches {
			b := &p.branches[i]
			if b.Remote {
				remotes = append(remotes, b)
			} else if !recent[b.Name] {
				locals = append(locals, b)
			}
		}
		section := func(name string, bs []*git.Branch) {
			seen := map[string]bool{}
			start := len(items)
			for _, b := range bs {
				if !match(b.Name) {
					continue
				}
				if !seen[name] {
					seen[name] = true
					items = append(items, branchItem{name: name, group: name, divider: start > 0})
				}
				if query == "" && p.folded[name] {
					break
				}
				depth, label := 1, b.Name
				if !p.flat && query == "" {
					key := name
					parts := strings.Split(b.Name, "/")
					hidden := false
					for _, part := range parts[:len(parts)-1] {
						key += "/" + part
						if !seen[key] {
							seen[key] = true
							items = append(items, branchItem{name: part, group: key, depth: depth, icon: glyph.WelcomeFolder})
						}
						depth++
						if p.folded[key] {
							hidden = true
							break
						}
					}
					if hidden {
						continue
					}
					label = parts[len(parts)-1]
				}
				items = append(items, branchItem{name: label, branch: b, depth: depth, icon: glyph.Git, hint: b.Upstream})
			}
		}
		groupOrder := func(bs []*git.Branch) {
			slices.SortFunc(bs, func(x, y *git.Branch) int { return strings.Compare(x.Name, y.Name) })
		}
		if !p.flat && query == "" {
			groupOrder(recentRows)
			// Keep the active prefix together when putting the current branch first.
			current := strings.SplitN(a.git.branch, "/", 2)[0]
			slices.SortStableFunc(recentRows, func(x, y *git.Branch) int {
				under := func(n string) bool { return n == current || strings.HasPrefix(n, current+"/") }
				if under(x.Name) == under(y.Name) {
					return 0
				}
				if under(x.Name) {
					return -1
				}
				return 1
			})
		}
		groupOrder(locals)
		groupOrder(remotes)
		section(locales.BranchRecent(), recentRows)
		section(locales.GitWindowLocal(), locals)
		section(locales.GitWindowRemote(), remotes)
	}
	return items
}
func (a *App) repoLabel(root string) string {
	for _, r := range a.git.roots {
		if r != root && filepath.Base(r) == filepath.Base(root) {
			if rel, err := filepath.Rel(a.realRoot, root); err == nil {
				return rel
			}
		}
	}
	return filepath.Base(root)
}

func (a *App) backBranchPage() {
	p := &a.git.picker
	if p.page == "" && p.repoPage {
		p.repoPage = false
		p.query = ""
		p.sel = 0
		return
	}
	p.target = nil
	p.page, p.query, p.sel = "", p.rootQuery, p.rootSel
	p.scrollTo(p.sel, style.Center)
}

// blocked: while a git job or fetch runs, the items that act stay greyed,
// but pages, repositories and groups still open, as IntelliJ's popup does
// during a fetch; Update and Push wait for a fetch of the app's own.
func (a *App) blocked(it branchItem) bool {
	busy := a.git.busy
	if it.sync {
		busy = a.git.busy
	}
	return it.disabled || busy && (it.run != nil || it.common)
}

func firstChoosable(items []branchItem) int {
	for i, it := range items {
		if it.group == "" && !it.disabled {
			return i
		}
	}
	return 0
}

func (a *App) branchPage(page string) {
	p := &a.git.picker
	if p.page == "" {
		p.rootQuery, p.rootSel = p.query, p.sel
	}
	p.page, p.query = page, ""
	p.sel = firstChoosable(a.branchItems())
	p.scrollTo(p.sel, style.Start)
}
func (a *App) chooseBranch(it branchItem) {
	p := &a.git.picker
	if a.blocked(it) {
		return
	}
	switch {
	case it.group != "":
		p.folded[it.group] = !p.folded[it.group]
	case it.repo != "":
		if a.git.generatingMessage {
			return
		}
		a.selectRepository(it.repo)
		p.repoPage, p.page, p.query, p.sel = true, "", "", 0
		p.recent, p.tags = nil, nil
		p.branches = p.repoBranches[it.repo]
		p.scrollTo(0, style.Start)
		a.loadRepoBranchExtras(it.repo)
		if it.branch != nil {
			p.target = it.branch
			a.branchPage("branch")
		}
	case it.common:
		p.open = false
		a.checkoutCommonBranch(it.branch.Name, slices.Clone(a.git.roots))
	case it.branch != nil:
		p.target = it.branch
		a.branchPage("branch")
	case it.page != "":
		a.branchPage(it.page)
	case it.run != nil:
		p.open = false
		it.run()
	}
}

// promptNewBranchHere is New Branch… from HEAD.
// promptNewBranchHere is New Branch from the branches popup: from HEAD,
// in every root under synchronous branch control.
func (a *App) promptNewBranchHere() {
	if !a.syncBranches() {
		a.promptNewBranch(a.git.branch, "")
		return
	}
	ctx, roots, labels := a.wsCtx, slices.Clone(a.git.roots), make(map[string]string)
	for _, r := range roots {
		labels[r] = a.repoLabel(r)
	}
	a.ask(&gitPrompt{
		title: locales.GitCreateNewBranch(), detail: fmt.Sprintf(locales.GitInRoots(), len(roots)), placeholder: "branch-name", submitLabel: locales.MsgCreate(),
		toggleLabel: locales.GitCheckoutBranch(), toggle: true,
		submit: func(name string, checkout bool) {
			a.runBranchJob(fmt.Sprintf(locales.GitCreatedBranch(), name), func() error {
				return eachRoot(roots, labels, func(r string) error { return git.CreateBranch(ctx, r, name, "", checkout) })
			})
		},
	})
}

// syncBranches is IntelliJ's synchronous branch control: in a workspace
// of several repositories, branch operations cover them all.
func (a *App) syncBranches() bool { return !a.cfg.GitPerRootBranches && len(a.git.roots) > 1 }

// commonBranch is the branch every root is on under synchronous branch
// control, which the toolbar names alone, or "".
func (a *App) commonBranch() string {
	if !a.syncBranches() {
		return ""
	}
	for _, r := range a.git.roots {
		if a.git.repositories[r].branch != a.git.branch {
			return ""
		}
	}
	return a.git.branch
}

// eachRoot runs op in each root, stopping at the first that fails, which
// it names.
func eachRoot(roots []string, labels map[string]string, op func(string) error) error {
	for _, r := range roots {
		if err := op(r); err != nil {
			return fmt.Errorf("%s: %w", labels[r], err)
		}
	}
	return nil
}

// branchButton opens the branch picker beside the project name.
func (a *App) branchButton() {
	shown := func() (branch, label string) {
		root := a.git.root
		branch = a.git.branch
		if r := a.editorRepository(); r != root {
			if b := a.git.repositories[r].branch; b != "" {
				root, branch = r, b
			}
		} else if branch == "" && a.git.requestedRoot != "" {
			// While another repository becomes current, its branch shows at once.
			root, branch = a.git.requestedRoot, a.git.repositories[a.git.requestedRoot].branch
		}
		if branch != "" && len(a.git.roots) > 1 && a.commonBranch() == "" {
			return branch, a.repoLabel(root) + " · " + branch
		}
		return branch, branch
	}
	on(a, func() string {
		if _, label := shown(); label != "" {
			return fmt.Sprint(label, "\x00", a.git.behind, a.git.unfetchedIncoming, a.git.ahead)
		}
		return ""
	}, func(key string) {
		if key == "" {
			return
		}
		branch, label := shown()
		b := titleMenuButton(locales.MsgSwitchBranch(), locales.MsgSwitchBranch2()+branch, a.flag(func() bool { return a.git.picker.open })).Ref(&a.branchAnchor)
		b.OnClick(a.do(func() {
			if a.git.picker.open {
				a.git.picker.open = false
				return
			}
			a.openBranchPicker()
		}))
		b.Children(func() {
			pal := theme.Of()
			glyph.Draw(glyph.Git, 16, pal.Muted)
			ui.Text(label).Style(style.FontSize(toolbarFontSize), style.TextColor(pal.Muted), style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1))
			// IntelliJ's incoming and outgoing marks, without counts.
			if a.git.behind > 0 {
				s := fmt.Sprintf(locales.BranchIncoming(), a.git.behind)
				glyph.Draw(glyph.Pull, 14, style.Palette.Accent).Label(s).Tooltip(s)
			} else if a.git.unfetchedIncoming {
				s := locales.GitUnfetchedIncoming()
				glyph.Draw(glyph.Pull, 14, style.Palette.Accent).Label(s).Tooltip(s)
			}
			if a.git.ahead > 0 {
				s := fmt.Sprintf(locales.BranchOutgoing(), a.git.ahead)
				glyph.Draw(glyph.Push, 14, pal.GitFileColor('A')).Label(s).Tooltip(s)
			}
			glyph.Draw(glyph.Restore, 16, pal.Muted)
		})
	})
}

// branchRows are the picker's rows, each keyed by what it shows.
func (a *App) branchRows() []branchRow {
	p := &a.git.picker
	items := a.branchItems()
	rows := make([]branchRow, len(items))
	seen := map[string]int{}
	for i, it := range items {
		k := fmt.Sprint(it.name, "\x00", it.group, "\x00", it.repo, "\x00", it.hint, it.depth, it.divider, it.page, a.blocked(it), p.folded[it.group] && p.query == "", it.branch != nil && it.branch.Current, it.icon != nil)
		if it.branch != nil && it.branch.Current {
			k += branchTracking(a.git.ahead, a.git.behind, a.git.unfetchedIncoming)
		}
		seen[k]++
		rows[i] = branchRow{it, fmt.Sprint(k, "#", seen[k])}
	}
	return rows
}

func (a *App) branchPickerPanel() {
	p := &a.git.picker
	titlePickerPanel(a, a.branchAnchor, 390, &p.open, func(available func() float32) {
		pal := theme.Of()
		ui.Row().Style(style.Width(style.Fill), style.Gap(4), style.Align(style.Center)).Children(func() {
			on(a, func() string { return fmt.Sprint(p.page, p.repoPage) }, func(string) { a.branchPickerHeader() })
		})
		on(a, func() string {
			switch {
			case p.loading:
				return "loading"
			case p.err != "":
				return "error"
			case len(a.branchItems()) == 0:
				return "empty"
			}
			return "list"
		}, func(state string) {
			switch state {
			case "loading":
				ui.Text(locales.MsgReadingBranches()).Style(style.Padding(6))
				return
			case "error":
				ui.Text(a.text(func() string { return p.err })).Style(style.TextColor(pal.Err), style.Padding(6))
				return
			case "empty":
				ui.Text(locales.BranchNoResults()).Style(style.TextColor(pal.Muted), style.Padding(6))
				return
			}
			rows := ui.NewMemoFunc(func() []branchRow { a.track(); return a.branchRows() }, func(x, y []branchRow) bool {
				return slices.EqualFunc(x, y, func(a, b branchRow) bool { return a.key == b.key })
			})
			p.list = ui.List(rows.Get, func(r branchRow) string { return r.key }, func(r branchRow, lr ui.ListRow) {
				it := r.branchItem
				b := ui.ButtonBase().KeepFocus().Style(style.Width(style.Fill), style.Height(24), style.Padding(1, 8, 1, float32(7+it.depth*14)), style.Gap(6), style.Radius(4), style.Align(style.Center),
					style.Dynamic(func() style.Attr {
						a.track()
						if p.sel == lr.Index() {
							return style.Background(pal.ListSelection)
						}
						return style.Hover(style.Background(pal.Pill))
					})).Label(it.name).Disabled(a.blocked(it))
				if it.divider {
					b.Style(style.BorderWidth(1, 0, 0, 0), style.BorderColor(pal.Separator))
				}
				b.OnClick(a.do(func() { p.sel = lr.Index(); a.chooseBranch(it) }))
				b.Children(func() {
					if it.group != "" {
						ic := glyph.Draw(glyph.Chevron, 10, pal.Muted)
						if !p.folded[it.group] || p.query != "" {
							ic.Style(style.Rotate(90))
						}
					}
					if it.repo != "" {
						i := slices.Index(a.git.roots, it.repo)
						ui.Box().Style(style.Width(12), style.Height(12), style.Radius(3), style.Background(repoColor(i)))
					} else if it.icon != nil {
						icon := it.icon
						tint := pal.Muted
						if it.branch != nil && it.branch.Current {
							icon = glyph.CurrentBranch
							tint = theme.CurrentBranch
						}
						glyph.Draw(icon, 14, tint)
					} else if it.group == "" {
						ui.Box().Style(style.Width(14))
					}
					ui.Text(it.name).Style(style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1))
					if it.branch != nil && it.branch.Current {
						if s := branchTracking(a.git.ahead, a.git.behind, a.git.unfetchedIncoming); s != "" {
							ui.Text(s).Style(style.TextColor(style.Palette.Accent))
						}
					}
					ui.Box().Style(style.Grow(1))
					if it.hint != "" {
						ui.Text(it.hint).Style(style.TextColor(pal.Muted), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1))
					}
					if it.branch != nil || it.repo != "" {
						glyph.Draw(glyph.Chevron, 10, pal.Muted)
					}
				})
			})
			p.list.Style(style.Width(style.Fill), style.Height(func() float32 { return min(float32(len(rows.Get())*24), 360, max(24, available()-50)) })).Label(locales.MsgBranches())
			p.list.ScrollTo(p.sel, style.Center)
			ui.OnCleanup(func() { p.list = nil })
		})
	})
}

// branchPickerHeader is the branch picker's search field with its
// buttons, made again for each page.
func (a *App) branchPickerHeader() {
	p := &a.git.picker
	pal := theme.Of()
	placeholder := locales.BranchSearch()
	if len(a.git.roots) > 1 {
		placeholder = locales.BranchRepoSearch()
		if p.repoPage {
			placeholder = a.repoLabel(a.git.requestedRoot) + " · " + locales.BranchSearch()
		}
	}
	if p.page != "" || p.repoPage {
		widget.IconButton(glyph.Back, commandLabel("Go Back"), commandLabel("Go Back"), false).OnClick(a.do(a.backBranchPage))
	}
	switch p.page {
	case "revision":
		placeholder = locales.BranchRef()
	case "branch":
		placeholder = p.target.Name
	}
	query := bind(a, &p.query, func() {
		p.sel = firstChoosable(a.branchItems())
		p.scrollTo(p.sel, style.Start)
	})
	ui.Row().Style(style.Height(29), style.Grow(1), style.Padding(0, 6), style.Gap(5), style.Align(style.Center), style.Radius(4), style.BorderWidth(1), style.BorderColor(pal.PopoverEdge)).Children(func() {
		glyph.Draw(glyph.Search, 14, pal.Muted)
		in := ui.TextInput(query).Placeholder(placeholder).OnSubmit(a.do(func() {
			if items := a.branchItems(); p.sel < len(items) {
				a.chooseBranch(items[p.sel])
			}
		}))
		in.Label(locales.MsgFilterBranches()).Style(style.Grow(1), style.MinWidth(0), style.BorderWidth(0), style.Background(style.Transparent)).AutoFocus()
		in.OnKey(func(ev ui.KeyEvent) bool {
			items := a.branchItems()
			done := true
			defer func() {
				if done {
					a.touch()
				}
			}()
			switch {
			case ev.Mods == ui.Cmd && ev.Key == ui.KeyK:
				p.open = false
				a.showCommitNavigator()
			case ev.Mods == ui.Shift|ui.Cmd && ev.Key == ui.KeyK:
				p.open = false
				a.reviewBranchPush()
			case ev.Mods == ui.Cmd && ev.Key == ui.KeyT && a.git.upstream != "":
				p.open = false
				a.reviewUpdate()
			case ev.Mods == ui.Alt|ui.Cmd && ev.Key == ui.KeyN:
				p.open = false
				a.promptNewBranchHere()
			case ev.Mods == 0 && ev.Key == ui.KeyEscape:
				if p.page != "" || p.repoPage {
					a.backBranchPage()
				} else {
					p.open = false
				}
			case ev.Mods == 0 && ev.Key == ui.KeyRight && p.query == "" && p.sel < len(items):
				it := items[p.sel]
				if it.repo != "" || it.branch != nil || it.group != "" && p.folded[it.group] {
					a.chooseBranch(it)
				}
			case ev.Mods == 0 && ev.Key == ui.KeyLeft && p.query == "":
				if p.page != "" || p.repoPage {
					a.backBranchPage()
				} else if p.sel < len(items) && items[p.sel].group != "" {
					p.folded[items[p.sel].group] = true
				}
			case ev.Mods == 0 && ev.Key == ui.KeyDown:
				p.sel = max(0, min(p.sel+1, len(items)-1))
				p.scrollTo(p.sel, style.Center)
			case ev.Mods == 0 && ev.Key == ui.KeyUp:
				p.sel = max(0, p.sel-1)
				p.scrollTo(p.sel, style.Center)
			default:
				done = false
			}
			return done
		})
	})
	if p.page == "" {
		widget.IconButton(glyph.CollapseChanges, locales.CommitCollapseAll(), locales.CommitCollapseAll(), false).OnClick(a.do(func() {
			for _, it := range a.branchItems() {
				if it.group != "" {
					p.folded[it.group] = true
				}
			}
			p.sel = firstChoosable(a.branchItems())
		}))
		widget.IconButton(glyph.Gear, locales.BranchGroup(), locales.CommitViewOptions(), false).Menu(func(m *ui.Menu) {
			m.Item(locales.BranchGroup()).Checked(!p.flat).OnClick(a.do(func() {
				p.flat = !p.flat
				p.sel = firstChoosable(a.branchItems())
			}))
		})
	}
}

func branchTracking(ahead, behind int, unfetched bool) string {
	var parts []string
	if behind > 0 {
		parts = append(parts, fmt.Sprintf("↙%d", behind))
	} else if unfetched {
		parts = append(parts, "↙")
	}
	if ahead > 0 {
		parts = append(parts, fmt.Sprintf("↗%d", ahead))
	}
	return strings.Join(parts, " ")
}

func (a *App) loadRepoBranchExtras(root string) {
	p := &a.git.picker
	ctx, gen, seq := a.wsCtx, a.gen, p.seq
	go func() {
		recent, tags := git.BranchExtras(ctx, root)
		a.post.Post(func() {
			if a.gen == gen && p.seq == seq && p.repoPage && a.git.requestedRoot == root {
				p.recent, p.tags = recent, tags
			}
		})
	}()
}
func repoColor(i int) style.Color {
	return theme.RepoColors[max(0, i)%len(theme.RepoColors)]
}

func (a *App) reviewBranchPush() {
	if a.git.picker.repoPage {
		a.openPush(a.git.requestedRoot)
	} else {
		a.reviewPush()
	}
}
