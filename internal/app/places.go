// INPUT: 编辑器光标、缓冲区版本、nav.Places 与相关项弹窗（defChoices）。
// OUTPUT: leave（记入后退历史与最近位置）、编辑位置的记录、书签（Toggle / Show Bookmarks）、Recent Locations 与 Last Edit Location。
// POS: IntelliJ 的书签与最近位置；列表借用定义 / 用法的预览弹窗。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/lsp"
	"revtrail/internal/nav"
	"revtrail/internal/theme"
	"revtrail/locales"
)

// leave records from, the place a jump leaves, for Go Back and Recent
// Locations.
func (a *App) leave(from nav.Entry) {
	a.hist.Push(from)
	a.visited.Add(from)
}

// noteEdit records where the user edits d in its editor st, focused or
// not: the caret of the focused one, once the text has changed by a key
// rather than from disk. The text as first shown is no edit.
func (a *App) noteEdit(d *doc, st *editor.State, focused bool) {
	v := d.buf.Version()
	if !d.editSeenSet {
		d.editSeen, d.editSeenSet = v, true
		return
	}
	if v == d.editSeen || !focused {
		return
	}
	d.editSeen = v
	if d.buf.Modified() && !st.ReadOnly {
		p := st.CursorPos()
		e := nav.Entry{Path: d.path, Line: p.Line, ByteColumn: p.Col}
		a.edits.Add(e)
		a.visited.Add(e)
		a.editBack = len(a.edits.List)
	}
}

// goToLastEdit is IntelliJ's Last Edit Location (Cmd+Shift+Backspace):
// the place edited last, other than the one the caret is at, and each
// press again the one before.
func (a *App) goToLastEdit() {
	here, ok := a.here()
	for i := min(a.editBack, len(a.edits.List)) - 1; i >= 0; i-- {
		e := a.edits.List[i]
		if ok && nav.Near(e, here) {
			continue
		}
		a.editBack = i
		a.cancelNav()
		if ok {
			a.leave(here)
		}
		a.openFile(e.Path, &editor.Pos{Line: e.Line, Col: e.ByteColumn})
		return
	}
}

// toggleBookmark is IntelliJ's Toggle Bookmark (F3): it marks the line
// of the caret, or takes its mark away.
func (a *App) toggleBookmark() {
	st, path := a.activeEditor(), a.activePath()
	if st == nil || path == "" {
		return
	}
	line := st.CursorPos().Line
	if i := slices.IndexFunc(a.bookmarks, func(b nav.Entry) bool { return b.Path == path && b.Line == line }); i >= 0 {
		a.bookmarks = slices.Delete(a.bookmarks, i, i+1)
	} else {
		a.bookmarks = append(a.bookmarks, nav.Entry{Path: path, Line: line})
	}
	a.saveConfigSoon()
}

// bookmarkMarks are the gutter's marks of a file's bookmarks.
func (a *App) bookmarkMarks(c *ui.Context, path string) []editor.GutterMark {
	var marks []editor.GutterMark
	for _, b := range a.bookmarks {
		if b.Path == path {
			marks = append(marks, editor.GutterMark{Line: b.Line, Color: theme.Of(c).Muted})
		}
	}
	return marks
}

// showBookmarks is IntelliJ's Show Bookmarks (Cmd+F3).
func (a *App) showBookmarks() {
	a.showPlaces(locales.PlacesBookmarks(), locales.MsgNoBookmarks(), a.bookmarks)
}

// showRecentLocations is IntelliJ's Recent Locations (Cmd+Shift+E): the
// places last visited or edited, the latest first, with their code; the
// key again shows only the places edited, as IntelliJ's Show changed
// only.
func (a *App) showRecentLocations() {
	title, list := locales.PlacesRecent(), a.visited.List
	if a.choices != nil && a.choices.title == title {
		title, list = locales.PlacesChanged(), a.edits.List
	}
	here, _ := a.here()
	var places []nav.Entry
	for _, e := range slices.Backward(list) {
		if !nav.Near(e, here) {
			places = append(places, e)
		}
	}
	a.showPlaces(title, locales.MsgNoRecentLocations(), places)
}

// showPlaces lists places with their code over the caret, as the
// usages of a symbol are; with no editor to show them over, it goes to
// the first.
func (a *App) showPlaces(title, none string, places []nav.Entry) {
	if len(places) == 0 {
		a.note(none, false)
		return
	}
	here, ok := a.here()
	if g := a.focus; g != nil && ok && a.activeEditor() != nil {
		targets := make([]target, len(places))
		for i, e := range places {
			targets[i] = target{path: e.Path, pos: lsp.Position{Line: e.Line, Character: e.ByteColumn}}
		}
		a.cancelNav()
		a.choices = &defChoices{g: g, from: here, enc: lsp.UTF8, locs: targets, title: title}
		a.git.peek = nil
		a.loadRelatedPreviews(a.choices)
		return
	}
	if ok {
		a.leave(here)
	}
	a.openFile(places[0].Path, &editor.Pos{Line: places[0].Line, Col: places[0].ByteColumn})
}
