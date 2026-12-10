// INPUT: config 记住的查找范围与 Go module 根。
// OUTPUT: 查找范围栏（项目 / 模块 / 目录 / 自定义范围）与目录选择。
// POS: Find in Files 的范围选择。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/config"
	"revtrail/internal/glyph"
	"revtrail/internal/search"
	"revtrail/internal/widget"
	"revtrail/internal/workspace"
	"revtrail/locales"
)

type findMode int

const (
	findProject findMode = iota
	findModule
	findDirectory
	findNamed
)

func (a *App) findScopeBar() {
	f := &a.find
	ui.Row().Style(s.Height(36), s.Width(s.Fill), s.Gap(3), s.Padding(0, 10), s.Align(s.Center)).Children(func() {
		for mode, title := range []string{locales.FindProjectScope(), locales.FindModule(), locales.FindDirectoryScope(), locales.FindScope()} {
			filterOption(title, title, a.flag(func() bool { return f.mode == findMode(mode) })).Style(s.FontSize(widget.FontSize(12))).OnClick(a.do(func() {
				f.mode = findMode(mode)
				f.editingScope = false
				switch f.mode {
				case findModule:
					a.loadFindModules()
				case findDirectory:
					if f.opts.Directory == "" {
						f.opts.Directory = a.root
						if p := a.activePath(); p != "" {
							f.opts.Directory = filepath.Dir(p)
						}
					}
				}
				a.runFind()
			}))
		}
		on(a, func() findMode { return f.mode }, func(mode findMode) { a.findScopeOptions(mode) })
	})
	a.when(func() bool { return f.editingScope }, a.findScopeEditor)
}

// findScopeOptions are what the find's scope mode chooses: a folder, a
// module or a named scope.
func (a *App) findScopeOptions(mode findMode) {
	f := &a.find
	switch mode {
	case findDirectory:
		field := ui.TextInput(bind(a, &f.opts.Directory, a.findSoon))
		field.OnSubmit(a.do(func() {
			a.runFind()
			f.field.Focus()
		}))
		field.Label(locales.FindDirectoryPath()).Style(s.Grow(1), s.Shrink(1))
		ui.Button("▾").KeepFocus().Label(locales.FindRecentDirectories()).Tooltip(locales.FindRecentDirectories()).Disabled(a.flag(func() bool { return len(f.recentDirs) == 0 })).Menu(func(m *ui.Menu) {
			for _, dir := range f.recentDirs {
				m.Item(dir).Checked(dir == f.opts.Directory).OnClick(a.do(func() {
					f.opts.Directory = dir
					a.runFind()
				}))
			}
		})
		ui.Button("…").KeepFocus().Label(locales.FindBrowseDirectory()).Tooltip(locales.FindBrowseDirectory()).Disabled(a.flag(func() bool { return f.picking })).OnClick(a.do(func() {
			a.pickFindDirectory()
		}))
		widget.GlyphButton(glyph.FindRecursive, locales.FindRecursive(), locales.FindRecursive(), a.flag(func() bool { return !f.shallow }), false).OnClick(a.do(func() {
			f.shallow = !f.shallow
			a.runFind()
		}))
	case findModule:
		ui.Box().Style(s.Grow(1))
		ui.Button(a.text(func() string { return a.moduleLabel(f.module) + "  ▾" })).KeepFocus().Disabled(a.flag(func() bool { return len(f.modules) == 0 })).Label(locales.FindChooseModule()).Menu(func(m *ui.Menu) {
			for _, dir := range f.modules {
				m.Item(a.moduleLabel(dir)).Checked(dir == f.module).OnClick(a.do(func() {
					f.module = dir
					a.runFind()
				}))
			}
		})
	case findNamed:
		ui.Box().Style(s.Grow(1))
		current := a.text(func() string {
			for _, n := range a.findScopeNames() {
				if n.id == f.namedScope {
					return n.title + "  ▾"
				}
			}
			return "  ▾"
		})
		ui.Button(current).KeepFocus().Label(locales.FindChooseScope()).Menu(func(m *ui.Menu) {
			for _, n := range a.findScopeNames() {
				m.Item(n.title).Checked(n.id == f.namedScope).OnClick(a.do(func() {
					f.namedScope = n.id
					f.editingScope = false
					a.runFind()
				}))
			}
		})
		ui.Button("…").KeepFocus().Label(locales.FindEditScope()).Tooltip(locales.FindEditScope()).OnClick(a.do(func() {
			f.editingScope = !f.editingScope
			f.originalName = ""
			if name, custom := strings.CutPrefix(f.namedScope, "custom/"); custom {
				f.originalName = name
			}
			f.editName = f.originalName
			f.editScope = f.savedScopes[f.originalName]
		}))
	}
}

func (a *App) pickFindDirectory() {
	f := &a.find
	pick, gen, initial := a.host.PickFolder, a.gen, a.findDirectoryPath(f.opts.Directory)
	f.picking = true
	go func() {
		dir, err := pick(initial)
		a.post.Post(func() {
			if gen != a.gen {
				return
			}
			f.picking = false
			if !f.open || f.mode != findDirectory {
				return
			}
			if err != nil {
				f.err = err
				return
			}
			if dir != "" {
				f.opts.Directory = dir
				a.rememberFindDirectory(dir)
				a.runFind()
			}
		})
	}()
}

func (a *App) findDirectoryPath(dir string) string {
	if filepath.IsAbs(dir) {
		return filepath.Clean(dir)
	}
	return filepath.Join(a.root, dir)
}

func (a *App) rememberFindDirectory(dir string) {
	dir = a.findDirectoryPath(dir)
	recent := a.find.recentDirs
	if len(recent) > 0 && recent[0] == dir {
		return
	}
	recent = slices.DeleteFunc(recent, func(p string) bool { return p == dir })
	a.find.recentDirs = slices.Insert(recent[:min(len(recent), 11)], 0, dir)
	a.saveConfigSoon()
}

func (a *App) moduleLabel(dir string) string {
	if dir == "" || dir == "." {
		return filepath.Base(a.root)
	}
	return dir
}

func (a *App) loadFindModules() {
	f := &a.find
	if f.modules != nil || f.moduleLoading || a.root == "" {
		return
	}
	rg, err := findRipgrep(a.root)
	if err != nil {
		f.err = err
		return
	}
	f.moduleLoading = true
	root, gen, ctx := a.root, a.gen, a.wsCtx
	go func() {
		dirs, err := search.ModuleRoots(ctx, rg, root)
		a.post.Post(func() {
			if a.gen != gen {
				return
			}
			f.moduleLoading = false
			if err != nil {
				if f.mode == findModule {
					f.err = err
					f.running = false
				}
				return
			}
			f.modules = dirs
			f.module = "."
			for _, dir := range dirs {
				if workspace.Within(filepath.Join(root, dir), a.activePath()) && (f.module == "." || len(dir) > len(f.module)) {
					f.module = dir
				}
			}
			if f.open && f.mode == findModule {
				a.runFind()
			}
		})
	}()
}

type findScopeName struct{ id, title string }

func (a *App) findScopeNames() []findScopeName {
	names := []findScopeName{
		{"", locales.FindProjectScope()}, {"current", locales.FindCurrentFile()},
		{"open", locales.FindOpenFiles()}, {"changed", locales.FindChangedFiles()},
		{"tests", locales.FindTests()}, {"production", locales.FindProduction()},
	}
	for _, name := range slices.Sorted(maps.Keys(a.find.savedScopes)) {
		names = append(names, findScopeName{"custom/" + name, name})
	}
	return names
}

func (a *App) findScopeEditor() {
	f := &a.find
	ui.Column().Style(s.Width(s.Fill), s.Padding(0, 10, 6, 10), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.TextInput(bind(a, &f.editName, nil)).Placeholder(locales.FindScopeName()).Style(s.Grow(1)).Label(locales.FindScopeName())
			ui.Button(locales.FindNewScope()).OnClick(a.do(func() {
				f.originalName, f.editName = "", ""
				f.editScope = config.FindScope{}
			}))
		})
		ui.TextInput(bind(a, &f.editScope.Include, nil)).Placeholder(locales.MsgIncludeGoCmd()).Style(s.Width(s.Fill)).Label(locales.FindScopeInclude())
		ui.TextInput(bind(a, &f.editScope.Exclude, nil)).Placeholder(locales.MsgExcludeTestGo()).Style(s.Width(s.Fill)).Label(locales.FindScopeExclude())
		ui.Row().Style(s.Align(s.Stretch), s.Width(s.Fill), s.Gap(4)).Children(func() {
			ui.Button(locales.Remove()).Disabled(a.flag(func() bool { return f.originalName == "" })).OnClick(a.do(func() {
				delete(f.savedScopes, f.originalName)
				f.namedScope = ""
				f.editingScope = false
				a.saveConfigSoon()
				a.runFind()
			}))
			ui.Box().Style(s.Grow(1))
			ui.Button(locales.Cancel()).OnClick(a.do(func() {
				f.editingScope = false
			}))
			valid := func() (string, bool) {
				name := strings.TrimSpace(f.editName)
				_, exists := f.savedScopes[name]
				return name, name != "" && (!exists || name == f.originalName)
			}
			ui.Button(locales.MsgSave()).Disabled(a.flag(func() bool { _, ok := valid(); return !ok })).OnClick(a.do(func() {
				name, ok := valid()
				if !ok {
					return
				}
				if f.savedScopes == nil {
					f.savedScopes = map[string]config.FindScope{}
				}
				delete(f.savedScopes, f.originalName)
				f.savedScopes[name] = f.editScope
				f.namedScope = "custom/" + name
				f.editingScope = false
				a.saveConfigSoon()
				a.runFind()
			}))
		})
	})
}

const testFileGlobs = "*_test.go,test_*.py,*_test.py,*.test.*,*.spec.*,**/test/**,**/tests/**,**/__tests__/**"

func (a *App) findTarget() (search.Options, search.FileScope) {
	f := &a.find
	opts := f.opts
	opts.Directory = ""
	scope := search.FileScope{}
	switch f.mode {
	case findDirectory:
		opts.Directory = a.findDirectoryPath(f.opts.Directory)
		opts.Shallow = f.shallow
	case findModule:
		opts.Directory = f.module
		for _, dir := range f.modules {
			rel, err := filepath.Rel(f.module, dir)
			if err == nil && rel != "." && filepath.IsLocal(rel) {
				scope.ExcludeDirs = append(scope.ExcludeDirs, filepath.ToSlash(rel))
			}
		}
	case findNamed:
		switch f.namedScope {
		case "current", "open":
			scope.Files = map[string]bool{}
			add := func(p string) {
				if d := a.docs[p]; d != nil && !d.untitled && !d.gone {
					scope.Files[p] = true
				}
			}
			if f.namedScope == "current" {
				add(a.activePath())
			} else {
				for _, g := range a.groups() {
					for _, p := range g.order {
						add(p)
					}
				}
			}
		case "changed":
			scope.Files = map[string]bool{}
			for _, ch := range a.git.changes {
				p := workspace.DocPath(a.root, a.realRoot, filepath.Join(ch.Root, filepath.FromSlash(ch.Path)))
				if workspace.Within(a.root, p) && ch.Status() != 'D' {
					scope.Files[p] = true
				}
			}
		case "tests":
			scope.Include = testFileGlobs
		case "production":
			scope.Exclude = testFileGlobs
		default:
			if name, ok := strings.CutPrefix(f.namedScope, "custom/"); ok {
				saved := f.savedScopes[name]
				scope.Include, scope.Exclude = saved.Include, saved.Exclude
			}
		}
	}
	return opts, scope
}
