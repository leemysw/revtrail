// INPUT: git.ReadMerge 与 internal/mergeui。
// OUTPUT: Resolve Conflicts 模态框与 *App 的桥接（打开、离开确认、应用结果并重载文档）。
// POS: 合并冲突解决器的应用层适配。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"path/filepath"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/git"
	"revtrail/internal/mergeui"
	"revtrail/internal/syntax"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

func (a *App) mergeEditor(path, text string, readOnly bool) *editor.State {
	buf := editor.NewBuffer(text)
	buf.SetLanguage(syntax.For(filepath.Base(path)))
	st := &editor.State{Buffer: buf, ReadOnly: readOnly, Theme: a.edTheme, Bindings: editorBindings()}
	a.applyEditorPrefs(st)
	return st
}

func (a *App) openMergeAt(root, path string) {
	if a.git.merge != nil || a.git.busy || !a.saveNamedFiles() {
		return
	}
	m := mergeui.NewWindow(root, path)
	a.git.merge = m
	ctx := a.wsCtx
	go func() {
		file, err := git.ReadMerge(ctx, root, path)
		a.post.Post(func() {
			if a.git.merge != m {
				return
			}
			if err != nil {
				m.Err = err.Error()
				return
			}
			m.SetLoaded(file, a.mergeEditor)
		})
	}()
}

func (a *App) leaveMerge(m *mergeui.Window, done func()) {
	if m.Busy {
		return
	}
	close := func() {
		a.git.merge = nil
		if done != nil {
			done()
		}
	}
	if !m.Dirty() {
		close()
		return
	}
	a.confirmAction("", locales.MergeDiscard(), "", locales.DiscardChanges(), close)
}

func (a *App) applyMerge(m *mergeui.Window) {
	path := workspace.DocPath(a.root, a.realRoot, filepath.Join(m.Root, m.Path))
	if d := a.docs[path]; d != nil && d.buf != nil && d.buf.Modified() {
		m.Err = locales.FileChangedBanner()
		return
	}
	result := m.ResultText()
	m.Busy = true
	ctx, root, choice := a.wsCtx, m.Root, m.Choice
	go func() {
		err := m.File.Apply(ctx, root, choice, result)
		a.post.Post(func() {
			if a.git.merge != m {
				return
			}
			m.Busy = false
			if err != nil {
				m.Err = err.Error()
				if m.File.Text {
					m.Choice = "result"
				}
				return
			}
			a.git.merge = nil
			if d := a.docs[path]; d != nil {
				a.reloadDoc(d)
			}
			a.refreshGit()
		})
	}()
}

func (a *App) mergePanel(c *ui.Context, m *mergeui.Window) {
	m.View(c, toolbarHeight+2, a.edTheme, a.actionConfirm != nil, mergeui.Host{
		NewEditor: a.mergeEditor,
		Confirm:   func(message string, run func()) { a.confirmAction("", message, "", locales.MergeContinue(), run) },
		Leave:     func(done func()) { a.leaveMerge(m, done) },
		Apply:     func() { a.applyMerge(m) },
	})
}
