// INPUT: 项目树选中项与打开的文档。
// OUTPUT: 重命名输入框、提交重命名并迁移标签、历史与固定状态。
// POS: 重命名的唯一实现；移动后同样经 renamed 同步状态。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/annotations"
	"revtrail/internal/nav"
	"revtrail/internal/syntax"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

type renamePrompt struct {
	path, name, err string
}

func (a *App) beginRename(path string) {
	if path == a.root || !workspace.Within(a.root, path) || isPlaceholder(path) {
		return
	}
	a.renameEntry = &renamePrompt{path: path, name: filepath.Base(path)}
}

func (a *App) renameField(q *renamePrompt) {
	ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
		input := ui.TextInput(bind(a, &q.name, nil))
		field := input.Label(locales.MsgRename()+filepath.Base(q.path)).Style(s.Grow(1), s.Height(20), s.Padding(0, 4), s.FontSize(widget.FontSize(12))).AutoFocus()
		// The name without its extension is chosen, as IntelliJ's.
		stem := strings.TrimSuffix(q.name, filepath.Ext(q.name))
		if stem == "" {
			stem = q.name
		}
		input.SetTextSelection(0, utf8.RuneCountInString(stem))
		input.OnSubmit(a.do(func() { a.submitRename(q) }))
		field.OnShortcut(0, ui.KeyEscape, a.do(func() { a.renameEntry = nil }))
		a.when(func() bool { return q.err != "" }, func() {
			ui.Text(a.text(func() string { return q.err })).Style(s.TextColor(theme.Of().Err), s.FontSize(widget.FontSize(11)))
		})
	})
}

func (a *App) submitRename(q *renamePrompt) {
	if a.renameEntry != q {
		return
	}
	name := q.name
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		q.err = "Enter a file name without path separators."
		return
	}
	dst := filepath.Join(filepath.Dir(q.path), name)
	if dst == q.path {
		a.renameEntry = nil
		return
	}
	gen := a.gen
	a.renameEntry = nil
	go func() {
		target, err := os.Lstat(dst)
		if err == nil {
			source, sourceErr := os.Lstat(q.path)
			if sourceErr == nil && strings.EqualFold(filepath.Base(q.path), name) && os.SameFile(source, target) {
				err = os.Rename(q.path, dst)
			} else {
				err = fmt.Errorf("an item with that name already exists")
			}
		} else if os.IsNotExist(err) {
			err = os.Rename(q.path, dst)
		}
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			if err != nil {
				q.err = "Could not rename: " + err.Error()
				a.renameEntry = q
				return
			}
			a.renamed(q.path, dst)
		})
	}()
}

func (a *App) renamed(old, dst string) {
	rewrite := func(p string) (string, bool) {
		if !workspace.Within(old, p) {
			return p, false
		}
		rel, _ := filepath.Rel(old, p)
		return filepath.Join(dst, rel), true
	}
	for _, entries := range [][]nav.Entry{a.hist.Back, a.hist.Forward, a.bookmarks, a.visited.List, a.edits.List} {
		for i := range entries {
			if next, ok := rewrite(entries[i].Path); ok {
				entries[i].Path = next
			}
		}
	}
	for i, p := range a.recent {
		if next, ok := rewrite(p); ok {
			a.recent[i] = next
		}
	}
	var moved []string
	for path := range a.docs {
		if workspace.Within(old, path) {
			moved = append(moved, path)
		}
	}
	for _, path := range moved {
		d := a.docs[path]
		if d == nil {
			continue
		}
		next, _ := rewrite(path)
		if m := a.serverFor(path); m != nil {
			m.Close(d.uri)
		}
		if !d.untitled {
			a.removeRecovery(d)
		}
		delete(a.docs, path)
		d.seq++
		d.loading = false
		d.path, d.uri, d.name = next, uriOf(next), filepath.Base(next)
		_ = annotations.Rename(path, next)
		d.gone = false
		d.md = nil
		d.closeHTMLPreview()
		d.hex = nil
		if d.buf != nil {
			d.buf.SetLanguage(syntax.For(d.name))
		}
		a.docs[next] = d
		for _, g := range a.groups() {
			for i, p := range g.order {
				if p == path {
					g.order[i] = next
				}
			}
			for i, p := range g.mru {
				if p == path {
					g.mru[i] = next
				}
			}
			if g.active == path {
				g.active = next
			}
			if g.preview == path {
				g.preview = next
			}
			if g.pinned[path] {
				delete(g.pinned, path)
				g.pinned[next] = true
			}
			if st := g.eds[path]; st != nil {
				delete(g.eds, path)
				g.eds[next] = st
				st.Label = d.name
			}
			if v, ok := g.pending[path]; ok {
				delete(g.pending, path)
				g.pending[next] = v
			}
			if v, ok := g.hexPreview[path]; ok {
				delete(g.hexPreview, path)
				g.hexPreview[next] = v
			}
			if v, ok := g.hexControls[path]; ok {
				v.Cancel()
				delete(g.hexControls, path)
				g.hexControls[next] = v
			}
			if v := g.pdfViews[path]; v != nil {
				v.close()
				delete(g.pdfViews, path)
			}
			if v, ok := g.markdownModes[path]; ok {
				delete(g.markdownModes, path)
				g.markdownModes[next] = v
			}
		}
		if d.buf == nil {
			d.stamp = fileStamp{}
			a.loadDoc(d)
		} else {
			if d.buf.Modified() {
				a.cacheRecovery(d)
			}
			if m := a.serverFor(next); m != nil && a.cfg.IsTrusted(a.root) {
				go a.openLanguageDocument(m, a.wsCtx, d, d.uri, d.buf.Snapshot())
			}
		}
	}
	for dir := range a.dirs {
		if workspace.Within(old, dir) {
			delete(a.dirs, dir)
		}
	}
	a.refreshDir(filepath.Dir(old))
	a.quick.files = nil
	a.filter.forQuery = ""
	a.revealInTree(dst)
	a.refreshGit()
	a.saveConfigSoon()
}
