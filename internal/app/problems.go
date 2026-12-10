// INPUT: 各文档的诊断。
// OUTPUT: Problems 工具窗口的列表与跳转。
// POS: 问题列表视图。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

type problemsState struct {
	query string
}

// problemLocation retains the buffer version so a click cannot use an obsolete row.
type problemLocation struct {
	path       string
	version    uint64
	diagnostic editor.Diagnostic
	ordinal    int
}

func (a *App) problemLocations() []problemLocation {
	var rows []problemLocation
	query := strings.ToLower(strings.TrimSpace(a.problems.query))
	for path, d := range a.docs {
		if d.buf == nil || d.diagnosticVersion != d.buf.Version() || !workspace.Within(a.root, path) {
			continue
		}
		for i, diagnostic := range d.diagnostics {
			if diagnostic.Start < 0 || diagnostic.Start > d.buf.Len() {
				continue
			}
			if query != "" && !strings.Contains(strings.ToLower(workspace.RelPath(a.root, path)+" "+diagnostic.Message+" "+diagnostic.Source), query) {
				continue
			}
			rows = append(rows, problemLocation{path: path, version: d.diagnosticVersion, diagnostic: diagnostic, ordinal: i})
		}
	}
	slices.SortFunc(rows, func(a, b problemLocation) int {
		if n := cmp.Compare(a.path, b.path); n != 0 {
			return n
		}
		if n := cmp.Compare(a.diagnostic.Start, b.diagnostic.Start); n != 0 {
			return n
		}
		if n := cmp.Compare(a.diagnostic.Severity, b.diagnostic.Severity); n != 0 {
			return n
		}
		if n := cmp.Compare(a.diagnostic.Message, b.diagnostic.Message); n != 0 {
			return n
		}
		return cmp.Compare(a.ordinal, b.ordinal)
	})
	return rows
}

func (a *App) openProblem(p problemLocation) {
	d := a.docs[p.path]
	if d == nil || d.buf == nil || d.buf.Version() != p.version || d.diagnosticVersion != p.version || !slices.Contains(d.diagnostics, p.diagnostic) {
		return
	}
	if here, ok := a.here(); ok {
		a.leave(here)
	}
	a.cancelNav()
	pos := d.buf.Pos(p.diagnostic.Start)
	a.openFile(p.path, &pos)
}

func (a *App) problemsNavigator() {
	ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Gap(6)).Children(func() {
		ui.Text(locales.ProblemsList()).Style(s.FontWeight(s.Bold))
		ui.SearchField(bind(a, &a.problems.query, nil)).Placeholder(locales.FilterProblems()).Label(locales.FilterProblems()).Style(s.Width(s.Fill))
		ui.Text(locales.ProblemsOpenFiles()).Style(s.FontSize(widget.FontSize(11)), s.TextColor(theme.Of().Muted), s.Width(s.Fill))
	})
	rows := ui.NewMemoFunc(func() []problemLocation { a.track(); return a.problemLocations() }, slices.Equal)
	on(a, func() string {
		switch {
		case len(rows.Get()) > 0:
			return ""
		case strings.TrimSpace(a.problems.query) != "":
			return locales.NoMatchingProblems()
		}
		return locales.NoProblemsOpenFiles()
	}, func(empty string) {
		if empty != "" {
			ui.Text(empty).Style(s.TextColor(theme.Of().Muted), s.Padding(10, 12), s.Width(s.Fill))
			return
		}
		ui.List(rows.Get, func(p problemLocation) problemLocation { return p }, func(p problemLocation, _ ui.ListRow) {
			pal := theme.Of()
			var pos editor.Pos
			if d := a.docs[p.path]; d != nil && d.buf != nil {
				pos = d.buf.Pos(p.diagnostic.Start)
			}
			label := locales.ProblemError()
			color := pal.Err
			switch p.diagnostic.Severity {
			case editor.SeverityWarning:
				label, color = locales.ProblemWarning(), pal.Muted
			case editor.SeverityInfo:
				label, color = locales.ProblemInfo(), pal.Muted
			case editor.SeverityHint:
				label, color = locales.ProblemHint(), pal.Dim
			}
			location := fmt.Sprintf("%s:%d:%d", workspace.RelPath(a.root, p.path), pos.Line+1, pos.Col+1)
			row := ui.ButtonBase().Style(s.Width(s.Fill), s.Padding(7, 10), s.Align(s.Start)).Label(label + ": " + p.diagnostic.Message + " — " + location).Tooltip(p.diagnostic.Message)
			row.OnClick(a.do(func() { a.openProblem(p) }))
			row.Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
					ui.Text(label+": "+p.diagnostic.Message).Style(s.FontSize(widget.FontSize(12)), s.TextColor(color), s.Width(s.Fill))
					ui.Text(location).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Muted), s.Width(s.Fill))
					if p.diagnostic.Source != "" {
						ui.Text(p.diagnostic.Source).Style(s.FontSize(widget.FontSize(11)), s.TextColor(pal.Dim), s.Width(s.Fill))
					}
				})
			})
		}).Style(s.Grow(1), s.Width(s.Fill)).Label(locales.ProblemsList())
	})
}
