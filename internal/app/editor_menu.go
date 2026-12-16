// INPUT: 编辑器状态、命令表与 git 改动。
// OUTPUT: 编辑器右键菜单中 App 追加的部分（Show Context Actions、Find Usages、Refactor、Go To、Copy Path/Reference、Compare with Clipboard、Open In、Git）。
// POS: 按 IntelliJ 顺序排列；mygo 自带的编辑区块固定在其前。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"path/filepath"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/git"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

// commandItem is a menu item for the command named name, showing its key
// and running it when chosen.
func (a *App) commandItem(m *ui.Menu, name, label string, disabled bool, run func()) {
	item := m.Item(label).Disabled(disabled)
	for _, cmd := range commands() {
		if cmd.name == name && cmd.shortcutKey != 0 {
			item = item.Shortcut(cmd.shortcutMods, cmd.shortcutKey)
			break
		}
	}
	item.OnClick(a.do(func() {
		run()
	}))
}

// editorMenu is what Revtrail adds to the editor's menu after the
// editing commands, in the order of IntelliJ's: Show Context Actions,
// Find Usages, Refactor, Go To,
// Copy Path/Reference, Compare with Clipboard, Open In and Git.
func (a *App) editorMenu(menu *ui.Menu, g *group, d *doc, st *editor.State) {
	at := func(fn func()) func() { return func() { a.focus = g; fn() } }
	a.commandItem(menu, "Show Context Actions", commandLabel("Show Context Actions"), st.ReadOnly, at(a.showContextActions))
	if r := st.Selection(); r.Anchor != r.Head {
		a.commandItem(menu, "Translate Selection", commandLabel("Translate Selection"), false, at(a.translateActiveSelection))
	}
	menu.Separator()
	a.commandItem(menu, "Find Usages", commandLabel("Find Usages"), false, func() {
		a.focus = g
		a.findUsages(false, false)
	})
	menu.Item(commandLabel("Find Callers")).OnClick(a.do(func() {
		a.focus = g
		a.findUsages(true, false)
	}))
	menu.Submenu(locales.MenuRefactor(), func(sub *ui.Menu) {
		a.commandItem(sub, "Refactor This…", commandLabel("Refactor This…"), st.ReadOnly, at(a.refactorThis))
		sub.Separator()
		a.commandItem(sub, "Rename…", commandLabel("Rename…"), st.ReadOnly, at(a.renameSymbol))
		sub.Separator()
		sub.Submenu(locales.MenuExtract(), func(ex *ui.Menu) {
			a.commandItem(ex, "Extract Variable…", locales.MenuVariable(), st.ReadOnly, at(a.extractVariable))
			a.commandItem(ex, "Extract Method…", locales.MenuMethod(), st.ReadOnly, at(a.extractMethod))
		})
		a.commandItem(sub, "Inline…", commandLabel("Inline…"), st.ReadOnly, at(a.inlineSymbol))
	})
	menu.Submenu(locales.EditorGoTo(), func(sub *ui.Menu) {
		a.commandItem(sub, "Go to Definition", locales.EditorDeclaration(), st.OnDefinition == nil, func() {
			a.focus = g
			st.OnDefinition(st.Buffer.Offset(st.CursorPos()))
		})
		a.commandItem(sub, "Go to Implementation(s)", locales.EditorImplementations(), st.OnDefinition == nil, func() {
			a.focus = g
			a.navigateAtCaret(navImplementation)
		})
		a.commandItem(sub, "Go to Type Declaration", locales.EditorTypeDeclaration(), st.OnDefinition == nil, func() {
			a.focus = g
			a.navigateAtCaret(navTypeDefinition)
		})
		a.commandItem(sub, "Go to Line", locales.EditorLine(), false, func() {
			a.focus = g
			a.openQuickPanel(":")
		})
		sub.Separator()
		a.commandItem(sub, "Next Problem", locales.EditorNextError(), false, func() { a.focus = g; a.goToProblem(1) })
		a.commandItem(sub, "Previous Problem", locales.EditorPreviousError(), false, func() { a.focus = g; a.goToProblem(-1) })
		sub.Separator()
		a.commandItem(sub, "Go Back", commandLabel("Go Back"), len(a.hist.Back) == 0, a.goBack)
		a.commandItem(sub, "Go Forward", commandLabel("Go Forward"), len(a.hist.Forward) == 0, a.goForward)
		a.commandItem(sub, "Last Edit Location", commandLabel("Last Edit Location"), len(a.edits.List) == 0, a.goToLastEdit)
	})
	menu.Separator()
	if !d.untitled {
		menu.Submenu(locales.TabCopyPathReference(), func(sub *ui.Menu) {
			a.copyReferenceMenuItems(sub, []string{d.path})
			sub.Separator()
			sub.Item(locales.EditorCodeReference()).OnClick(a.do(func() {
				ref := a.codeReference(d, st)
				a.services.WriteClipboard(ref)
				a.note(locales.MsgCopied()+ref+".", false)
			}))
			if link := a.webLink(d, st); link != "" {
				host := hostName(a.git.web)
				sub.Item(locales.EditorHostLink(host)).OnClick(a.do(func() {
					a.services.WriteClipboard(link)
					a.note(locales.MsgCopiedThe()+host+locales.MsgLink(), false)
				}))
			}
		})
	}
	menu.Item(locales.EditorCompareWithClipboard()).OnClick(a.do(func() {
		text := st.SelectedText()
		what := locales.EditorSelection()
		if text == "" {
			text, what = st.Buffer.String(), d.name
		}
		a.focus = g
		a.compareTexts(what+" ↔ "+locales.EditorClipboard(), "clipboard:"+d.path, text, a.services.ReadClipboard())
	}))
	if d.untitled {
		return
	}
	menu.Separator()
	a.openInMenu(menu, d.path, false, func(sub *ui.Menu) {
		if link := a.webLink(d, st); link != "" {
			sub.Item(hostName(a.git.web)).OnClick(a.do(func() {
				a.services.OpenURL(link)
			}))
		}
	})
	if workspace.Within(a.root, d.path) {
		a.commandItem(menu, "Select in Project View", locales.TabSelectInProject(), false, func() {
			a.sidebarOff, a.navigator = false, navFiles
			a.revealInTree(d.path)
		})
	}
	if _, _, ok := a.repoRelativePath(d.path); ok && a.git.root != "" {
		changes := slices.DeleteFunc(a.changesUnder([]string{d.path}), func(ch git.Change) bool { return changeID(ch) != d.path })
		menu.Submenu("Git", func(sub *ui.Menu) {
			sub.Item(commandLabel("Git: Annotate with Git Blame")).Checked(d.blameOpen).OnClick(a.do(func() {
				a.focus = g
				a.activateIn(g, d.path)
				a.toggleGitBlame()
			}))
			sub.Item(locales.GitFileHistory()).OnClick(a.do(func() {
				a.openFileHistoryOf(d.path)
			}))
			sub.Item(locales.ProjectShowDiff()).Disabled(len(changes) == 0).OnClick(a.do(func() {
				a.showGitDiff(changes[0], false)
			}))
			sub.Item(commandLabel("Git: Compare with Branch…")).OnClick(a.do(func() {
				a.promptCompareBranches()
			}))
			sub.Separator()
			sub.Item(locales.EditorRollbackLines()).Disabled(len(changes) == 0 || st.ReadOnly).OnClick(a.do(func() {
				st.Run(editor.RevertHunk)
			}))
			sub.Item(locales.ProjectRollback()).Disabled(len(changes) == 0).OnClick(a.do(func() {
				a.discardGitChanges(changes)
			}))
		})
	}
}

// copyReferenceMenuItems are the path items of Copy Path/Reference.
func (a *App) copyReferenceMenuItems(sub *ui.Menu, paths []string) {
	join := func(f func(string) string) string {
		out := ""
		for i, p := range paths {
			if i > 0 {
				out += "\n"
			}
			out += f(p)
		}
		return out
	}
	a.commandItem(sub, "Copy Path", locales.TabAbsolutePath(), false, func() {
		a.services.WriteClipboard(join(func(p string) string { return p }))
	})
	a.commandItem(sub, "Copy Path From Content Root", locales.TabPathFromRoot(), false, func() {
		a.services.WriteClipboard(join(a.rootPath))
	})
	sub.Item(locales.TabFileName()).OnClick(a.do(func() {
		a.services.WriteClipboard(join(filepath.Base))
	}))
}
