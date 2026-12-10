// INPUT: 提交列表与列宽。
// OUTPUT: 日志表格的列定义与行绘制（按 IntelliJ：无表头、24pt 行、圆角选中、合并提交置灰、文本筛选的匹配加粗）；分支 / 标签按 IntelliJ 的标签图标与灰字靠右画在提交信息列内（refLabels、refLabel）。
// POS: 日志表格的公共绘制件。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/git"
	"revtrail/internal/glyph"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// The Git log as IntelliJ's: one log component, in the Git tool window
// or in an editor tab, which opens with the tool window's filters and
// then keeps its own. Its rows are a table: the graph, the subject with
// the branches and tags at its right end, who made the commit, when, and
// its hash.

// gitLogTab is the log's tab. It is not kept between launches.
const gitLogTab = diffTabPrefix + "log"

// openGitLog shows the log in an editor tab, in the focused group, where
// it is already open if it is.
func (a *App) openGitLog() {
	for _, g := range a.groups() {
		if g.has(gitLogTab) && g.diffs[gitLogTab] != nil {
			a.activateIn(g, gitLogTab)
			return
		}
	}
	g := a.focus
	if g.diffs == nil {
		g.diffs = map[string]*gitDiffTab{}
	}
	w := &a.git.logWindow
	g.diffs[gitLogTab] = &gitDiffTab{name: "Git Log", log: &gitLogWindow{filter: w.filter, scope: w.scope}}
	g.addTab(gitLogTab, len(g.order))
	a.activateIn(g, gitLogTab)
	a.term.maximized = noToolWin
}

// logRowHeight is IntelliJ's (Table.rowHeight).
const logRowHeight = 24

type logTableColumns struct{ graph, author, date, hash float32 }

func logColumns(width float32, lanes int) logTableColumns {
	columns := logTableColumns{graph: max(62, graphX(max(lanes, 1)-1)+graphLane), date: 92}
	if width >= 900 {
		columns.author = 140
	}
	if width >= 1100 {
		columns.hash = 72
	}
	return columns
}

func (columns logTableColumns) minimumWidth() float32 {
	count := 3
	if columns.author > 0 {
		count++
	}
	if columns.hash > 0 {
		count++
	}
	return columns.graph + columns.author + columns.date + columns.hash + 160 + 24 + float32(count-1)*12
}

// logRow is the log's row of its i-th commit.
func (a *App) logRow(v *gitLogWindow, cm git.Commit, columns func() logTableColumns, graphVisible func() bool) {
	// IntelliJ's table row: no hover, a selection with small rounded corners
	// (the list's), and a merge commit's text grayed.
	row := ui.Row().Style(style.Width(style.Fill), style.Height(logRowHeight), style.Padding(0, 8), style.Gap(12), style.Align(style.Center), style.Radius(4)).
		Label(cm.Subject).Tooltip(cm.Short + " " + cm.Subject)
	text := theme.Of().Text
	if len(cm.Parents) > 1 {
		text = theme.Of().Muted
	}
	row.ContextMenu(func(m *ui.Menu) {
		a.commitContextMenu(m, cm)
	})
	row.Children(func() {
		a.when(func() bool { return len(a.git.roots) > 1 }, func() {
			// IntelliJ's root color: a stripe at the row's left edge.
			ui.Box().Style(style.Width(3), style.Height(16), style.Radius(1.5), style.Position(style.Absolute), style.Left(2), style.Top((logRowHeight-16)/2), style.Background(repoColor(slices.Index(a.git.roots, cm.Root)))).Tooltip(a.repoLabel(cm.Root))
		})
		graph := ui.Box().Style(style.Width(func() float32 { return columns().graph }), style.Height(logRowHeight), style.NoShrink(true))
		graph.Children(func() {
			ui.Show(graphVisible, func() {
				lanes := ui.Box().Style(style.Position(style.Absolute), style.Left(0), style.Top(0), style.Right(0), style.Bottom(0)).Label(locales.GitLogGraph() + " " + cm.Short)
				lanes.Draw(func(p *ui.Painter, r ui.Rect) { drawGraphRowLanes(p, r, cm, max(v.lanesW, 1)) })
				ui.Watch(func() int { a.track(); return v.lanesW }, func(_, _ int) { lanes.Repaint() })
				// Decorated tips carry author identity; ordinary commits keep compact dots.
				if len(cm.Refs) > 0 {
					ui.Box().Style(style.Width(18), style.Height(18), style.Position(style.Absolute), style.Left(graphX(cm.Lane)-9), style.Top((logRowHeight-18)/2), style.Radius(9), style.BorderWidth(1.5), style.BorderColor(laneColor(cm.Lane)), style.Background(theme.Of().Sidebar), style.Align(style.Center), style.Justify(style.Center)).Children(func() { a.personAvatar(cm.Author, cm.Email, 14) })
				}
			})
		})
		ui.Row().Style(style.Grow(1), style.Shrink(1), style.Basis(0), style.Gap(5), style.Align(style.Center)).Children(func() {
			on(a, func() git.LogFilter { return v.loaded }, func(f git.LogFilter) {
				if hits := logMatches(cm.Subject, f); len(hits) > 0 {
					// IntelliJ's vcs.log.filter.text.highlight.matches.
					ui.Row().Style(style.Align(style.Stretch), style.MinWidth(0), style.Shrink(1), style.Overflow(style.Clip)).Children(func() {
						widget.HighlightTextStyle(cm.Subject, hits, 0, 13, text)
					})
					return
				}
				ui.Text(cm.Subject).Style(style.TextColor(text), style.SingleLine(true), style.Ellipsis("…"), style.Shrink(1))
			})
			a.when(func() bool { return v.outgoing[cm.Hash] }, func() {
				ui.Text("↑").Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent), style.NoShrink(true)).Tooltip(locales.MsgNotPushedYet())
			})
			a.when(func() bool { return v.incoming[cm.Hash] }, func() {
				ui.Text("↓").Style(style.FontWeight(style.Bold), style.TextColor(style.Palette.Accent), style.NoShrink(true)).Tooltip(locales.GitIncomingCommit())
			})
			labels := refLabels(cm.Refs)
			if len(labels) == 0 {
				return
			}
			ui.Box().Style(style.Grow(1), style.MinWidth(8))
			ui.Row().Style(style.NoShrink(true), style.MaxWidth(320), style.Gap(8), style.Align(style.Center)).Tooltip(strings.Join(labels, "\n")).Children(func() {
				// The labels' colors follow the current branch and the remotes.
				on(a, func() string {
					return a.git.root + "\x00" + a.git.branch + "\x00" + strings.Join(a.git.remotes, "\x00")
				}, func(string) {
					current := cm.Root == "" || cm.Root == a.git.root
					for _, l := range labels[:min(2, len(labels))] {
						a.refLabel(cm, l, current)
					}
				})
				if len(labels) > 2 {
					ui.Textf("+%d", len(labels)-2).Style(style.TextColor(theme.Of().Muted), style.NoShrink(true))
				}
			})
		})
		ui.Show(func() bool { return columns().author > 0 }, func() {
			ui.Text(authors(cm)).Style(style.Width(func() float32 { return columns().author }), style.NoShrink(true), style.TextColor(text), style.SingleLine(true)).Tooltip(authors(cm))
		})
		ui.Show(func() bool { return columns().date > 0 }, func() {
			ui.Text(shortDate(cm.Date, time.Now())).Style(style.Width(func() float32 { return columns().date }), style.NoShrink(true), style.TextColor(text), style.SingleLine(true)).Tooltip(cm.Date.Format(time.RFC1123))
		})
		ui.Show(func() bool { return columns().hash > 0 }, func() {
			ui.Text(cm.Short).Style(style.Width(func() float32 { return columns().hash }), style.NoShrink(true), style.TextColor(theme.Of().Dim), style.SingleLine(true))
		})
	})
}

// refLabels are a commit's branch and tag names as IntelliJ's log labels
// them: HEAD and remote HEADs left out, and a local branch with the
// remote branch of the same name at the same commit shown once, as
// "origin & main".
func refLabels(refs []string) []string {
	var labels []string
	merged := map[string]bool{}
	for _, ref := range refs {
		if ref == "HEAD" || strings.HasSuffix(ref, "/HEAD") || merged[ref] {
			continue
		}
		label := ref
		for _, other := range refs {
			if remote, ok := strings.CutSuffix(other, "/"+ref); ok && remote != "" && !strings.Contains(remote, "/") {
				label = remote + " & " + ref
				merged[other] = true
				break
			}
		}
		labels = append(labels, label)
	}
	return labels
}

// refLabel draws a label of refLabels as IntelliJ's log does: an icon for
// each name it stands for, colored by kind, then the label in gray.
func (a *App) refLabel(cm git.Commit, label string, current bool) {
	pal := theme.Of()
	ui.Row().Style(style.Shrink(1), style.MinWidth(0), style.Gap(3), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Align(style.Stretch), style.NoShrink(true)).Children(func() {
			for i, name := range refNames(label) {
				color := pal.RefLocal
				switch {
				case slices.Contains(cm.Tags, name):
					color = pal.RefTag
				case current && name == a.git.branch:
					color = pal.RefHead
				case a.isRemoteRef(name):
					color = pal.RefRemote
				}
				icon := glyph.Draw(glyph.RefLabel, 14, color)
				if i > 0 {
					icon.Style(style.Margin(0, 0, 0, -8))
				}
			}
		})
		ui.Text(label).Style(style.TextColor(pal.Muted), style.SingleLine(true), style.Ellipsis("…"), style.MaxWidth(200), style.Shrink(1))
	})
}

// isRemoteRef reports whether a ref is a remote branch, as origin/main.
func (a *App) isRemoteRef(name string) bool {
	remote, _, ok := strings.Cut(name, "/")
	return ok && (slices.Contains(a.git.remotes, remote) || len(a.git.remotes) == 0 && remote == "origin")
}

// refNames are the names a label of refLabels stands for.
func refNames(label string) []string {
	if remote, local, ok := strings.Cut(label, " & "); ok {
		return []string{local, remote + "/" + local}
	}
	return []string{label}
}

type logMatchCacheKey struct {
	text          string
	regexp        bool
	caseSensitive bool
}

var (
	logMatchMu    sync.Mutex
	logMatchKey   logMatchCacheKey
	logMatchRE    *regexp.Regexp
	logMatchValid bool
)

// logMatches are the byte offsets of the characters in s the log's text
// filter f matched, as widget.HighlightText takes them.
func logMatches(s string, f git.LogFilter) []int {
	query := strings.TrimSpace(f.Text)
	if query == "" {
		return nil
	}
	key := logMatchCacheKey{text: query, regexp: f.Regexp, caseSensitive: f.CaseSensitive}
	logMatchMu.Lock()
	var re *regexp.Regexp
	if logMatchValid && logMatchKey == key {
		re = logMatchRE
	} else {
		expr := query
		if !f.Regexp {
			expr = regexp.QuoteMeta(query)
		}
		if !f.CaseSensitive {
			expr = "(?i)" + expr
		}
		compiled, err := regexp.Compile(expr)
		logMatchKey = key
		logMatchValid = true
		if err == nil {
			logMatchRE = compiled
		} else {
			logMatchRE = nil
		}
		re = logMatchRE
	}
	logMatchMu.Unlock()
	if re == nil {
		return nil
	}
	var hits []int
	for _, m := range re.FindAllStringIndex(s, -1) {
		for i := range s[m[0]:m[1]] {
			hits = append(hits, m[0]+i)
		}
	}
	return hits
}
