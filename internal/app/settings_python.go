// INPUT: 工作区会话的 PythonInterpreter、config 的 PythonInterpreters / TermNoVenv，pyenv 发现的解释器与包。
// OUTPUT: 设置里的 Python 面板（项目解释器选择、添加、新建 .venv、已装的包），pythonPath 给 ty 的解释器，pythonEnvironment 给终端激活的环境；改动后、或终端里装包 / 新建 .venv 后重启 ty。
// POS: PyCharm 的 Project › Python Interpreter 在 Revtrail 里的对应：解释器按项目保存。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"revtrail/internal/glyph"
	"revtrail/internal/pyenv"
	"revtrail/internal/shellpath"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

// pythonSettings is what the Python pane found for the open project.
type pythonSettings struct {
	root            string // the project they were found for
	interpreters    []pyenv.Interpreter
	auto            pyenv.Interpreter // what Automatic resolves to, as ty finds it
	hasAuto         bool
	packages        map[string][]pyenv.Package // by environment folder
	loading, loaded bool
	again           bool // something changed while loading: load once more
	creating        bool
	err             string
}

// pythonPath is the interpreter chosen for the project, absolute; "" is
// Automatic.
func (a *App) pythonPath() string {
	p := a.python
	if p != "" && !filepath.IsAbs(p) && a.root != "" {
		p = filepath.Join(a.root, p)
	}
	return p
}

// choosePython makes p the project's interpreter, kept relative to the
// project when inside it so that the project may move, and restarts ty
// with it.
func (a *App) choosePython(p string) {
	if rel, err := filepath.Rel(a.root, p); p != "" && err == nil && filepath.IsLocal(rel) {
		p = rel
	}
	if p == a.python {
		return
	}
	a.python = p
	a.settingsChanged()
	if a.root != "" {
		a.resetPythonServer()
		a.openServerDocuments(a.langs[langPython].server)
	}
}

// pythonEnvironment is the project's environment, as terminals activate
// it and ty resolves imports in it: the chosen one, else the project's own
// .venv; false for a system interpreter or none.
func (a *App) pythonEnvironment() (pyenv.Interpreter, bool) {
	if a.root == "" {
		return pyenv.Interpreter{}, false
	}
	if p := a.pythonPath(); p != "" {
		return pyenv.Environment(p)
	}
	return pyenv.Project(a.root)
}

// pythonWatchEvery is how often watchPython looks.
var pythonWatchEvery = 2 * time.Second

// watchPython notices what a terminal does to the project's environment,
// as pip install or uv venv: when its packages change, or a .venv
// appears, ty restarts to resolve imports in it and the pane lists it
// anew, as PyCharm rescans after an install.
func (a *App) watchPython() {
	ctx, post := a.wsCtx, a.post
	a.pythonStamp = a.pythonState()
	go func() {
		tick := time.NewTicker(pythonWatchEvery)
		defer tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-tick.C:
				post.Post(func() {
					if ctx.Err() != nil {
						return
					}
					if s := a.pythonState(); s != a.pythonStamp {
						a.pythonStamp = s
						a.resetPythonServer()
						a.openServerDocuments(a.langs[langPython].server)
						a.reloadPythons()
					}
				})
			}
		}
	}()
}

// pythonState is the project's environment and when its site-packages
// last changed.
func (a *App) pythonState() string {
	in, ok := a.pythonEnvironment()
	if !ok {
		return ""
	}
	s := in.Prefix
	sites, _ := filepath.Glob(filepath.Join(in.Prefix, "lib", "python3*", "site-packages"))
	sites = append(sites, filepath.Join(in.Prefix, "Lib", "site-packages"))
	for _, site := range sites {
		if fi, err := os.Stat(site); err == nil {
			s += "|" + fi.ModTime().String()
		}
	}
	return s
}

// loadPythons looks for the interpreters in the background.
func (a *App) loadPythons() {
	ps := &a.settings.python
	if ps.loading {
		return
	}
	ps.loading = true
	root, extra, post := a.root, slices.Clone(a.cfg.PythonInterpreters), a.post
	if p := a.pythonPath(); p != "" {
		extra = append(extra, p)
	}
	go func() {
		_ = shellpath.Wait(context.Background())
		home, _ := os.UserHomeDir()
		found := pyenv.Discover(home, root, extra...)
		auto, hasAuto := pyenv.Project(root)
		if !hasAuto {
			if p, err := exec.LookPath("python3"); err == nil {
				auto, err = pyenv.Inspect(p)
				hasAuto = err == nil
			}
		}
		packages := map[string][]pyenv.Package{}
		for _, in := range append(slices.Clone(found), auto) {
			if _, ok := packages[in.Prefix]; !ok && in.Prefix != "" {
				packages[in.Prefix] = in.Packages()
			}
		}
		post.Post(func() {
			again := ps.again && a.root == root
			*ps = pythonSettings{root: root, interpreters: found, auto: auto, hasAuto: hasAuto, packages: packages, loaded: true, err: ps.err}
			if again {
				a.reloadPythons()
			}
		})
	}()
}

// reloadPythons finds the interpreters and packages anew, when the pane
// has shown them for this project.
func (a *App) reloadPythons() {
	ps := &a.settings.python
	switch {
	case ps.loading:
		ps.again = true
	case ps.loaded && ps.root == a.root:
		ps.loaded = false
		a.loadPythons()
	}
}

// addPython asks for an environment's folder, or its bin folder, and
// makes its interpreter the project's.
func (a *App) addPython() {
	pick, start := a.host.PickFolder, a.root
	go func() {
		p, err := pick(start)
		if err != nil || p == "" {
			return
		}
		in, ierr := pyenv.Inspect(p)
		var packages []pyenv.Package
		if ierr == nil {
			packages = in.Packages()
		}
		a.post.Post(func() {
			ps := &a.settings.python
			if ierr != nil {
				ps.err = locales.PythonInvalid(p)
				return
			}
			ps.err = ""
			if !slices.Contains(a.cfg.PythonInterpreters, in.Path) {
				a.cfg.PythonInterpreters = append(slices.Clone(a.cfg.PythonInterpreters), in.Path)
			}
			if !slices.ContainsFunc(ps.interpreters, func(x pyenv.Interpreter) bool { return x.Path == in.Path }) {
				ps.interpreters = append(slices.Clone(ps.interpreters), in)
			}
			if ps.packages == nil {
				ps.packages = map[string][]pyenv.Package{}
			}
			ps.packages[in.Prefix] = packages
			a.choosePython(in.Path)
		})
	}()
}

// createVenv makes a .venv in the project with the chosen interpreter's
// Python, as PyCharm's new Virtualenv environment, and chooses it.
func (a *App) createVenv() {
	ps := &a.settings.python
	base := ""
	if in, ok := a.chosenPython(); ok {
		base = in.Base()
	}
	if base == "" {
		for _, in := range ps.interpreters {
			if in.Kind == pyenv.System {
				base = in.Path
				break
			}
		}
	}
	if base == "" {
		ps.err = locales.PythonNoBase()
		return
	}
	ps.creating, ps.err = true, ""
	dir, post, gen := filepath.Join(a.root, ".venv"), a.post, a.gen
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		in, err := pyenv.CreateVenv(ctx, base, dir)
		post.Post(func() {
			ps.creating = false
			if a.gen != gen {
				return
			}
			if err != nil {
				ps.err = locales.PythonCreateFailed(err.Error())
				return
			}
			a.choosePython(in.Path)
			a.reloadPythons() // find it, and its packages
		})
	}()
}

// chosenPython is the interpreter the project uses, as the pane shows it.
func (a *App) chosenPython() (pyenv.Interpreter, bool) {
	ps := &a.settings.python
	p := a.pythonPath()
	if p == "" {
		return ps.auto, ps.hasAuto
	}
	for _, in := range ps.interpreters {
		if in.Path == p {
			return in, true
		}
	}
	return pyenv.Interpreter{}, false
}

// pythonLabel draws an interpreter as PyCharm's list does: the Python
// icon, its version and environment, then its path dimmed.
func pythonLabel(title, path string) {
	glyph.File("x.py", 16).Style(style.NoShrink(true))
	ui.Text(title).Style(style.SingleLine(true), style.NoShrink(true))
	ui.Text(path).Style(style.SingleLine(true), style.Ellipsis("…"), style.MinWidth(0), style.Shrink(1), style.Opacity(0.6))
}

func pythonTitle(in pyenv.Interpreter) string {
	t := "Python " + in.Version
	if in.Version == "" {
		t = "Python"
	}
	if n := in.Name(); n != "" {
		t += " (" + n + ")"
	}
	return t
}

// pythonChoiceLabel names a choice of the picker: "" is Automatic.
func (a *App) pythonChoiceLabel(p string) (title, path string) {
	ps := &a.settings.python
	if p == "" {
		switch {
		case !ps.loaded:
			return locales.PythonAutomatic("…"), ""
		case ps.hasAuto:
			return locales.PythonAutomatic(pythonTitle(ps.auto)), ps.auto.Path
		}
		return locales.PythonAutomatic(locales.PythonNone()), ""
	}
	for _, in := range ps.interpreters {
		if in.Path == p {
			return pythonTitle(in), in.Path
		}
	}
	return locales.PythonMissing(), p
}

func (a *App) pythonPane() {
	on(a, func() string { return a.root }, a.pythonProjectPane)
}

func (a *App) pythonProjectPane(root string) {
	ps := &a.settings.python
	if root == "" {
		footnote(locales.PythonNoProject())
		return
	}
	if !ps.loaded || ps.root != root {
		ps.loaded = ps.loaded && ps.root == root
		a.loadPythons()
	}
	heading(locales.PythonInterpreterOf(filepath.Base(root)))
	card(func() {
		a.pythonPicker()
		widget.IconButton(glyph.Plus, locales.PythonAdd(), locales.PythonAdd(), false).OnClick(a.addPython)
	})
	a.when(func() bool { return ps.err != "" }, func() {
		ui.Text(a.text(func() string { return ps.err })).Style(style.FontSize(widget.FontSize(12)), style.TextColor(theme.Of().Err), style.Padding(0, 4))
	})
	footnote(locales.PythonHint())
	a.when(func() bool { return !ps.hasVenv(a.root) }, func() {
		card(func() {
			labeled(locales.PythonNewVenv(), locales.PythonNewVenvHint())
			ui.Button(a.text(func() string {
				if ps.creating {
					return locales.PythonCreating()
				}
				return locales.PythonCreateVenv()
			})).Disabled(a.flag(func() bool { return ps.creating || !ps.loaded })).OnClick(a.do(a.createVenv))
		})
	})
	heading(locales.PythonPackages())
	a.live(func() {
		in, ok := a.chosenPython()
		packages := ps.packages[in.Prefix]
		if !ok || len(packages) == 0 {
			footnote(locales.PythonNoPackages())
			return
		}
		pal := theme.Of()
		ui.Column().Style(style.Width(style.Fill), style.Radius(10), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Padding(4, 0)).Children(func() {
			row := func(name, version string, head bool) {
				ui.Row().Style(style.Width(style.Fill), style.Padding(4, 14), style.Gap(12)).Children(func() {
					color := pal.Text
					if head {
						color = pal.Muted
					}
					ui.Text(name).Style(style.Grow(1), style.MinWidth(0), style.SingleLine(true), style.Ellipsis("…"), style.TextColor(color), style.FontSize(widget.FontSize(12)))
					ui.Text(version).Style(style.Width(140), style.SingleLine(true), style.TextColor(pal.Muted), style.FontSize(widget.FontSize(12)))
				})
			}
			row(locales.PythonPackage(), locales.PythonVersion(), true)
			ui.ScrollView().Style(style.Width(style.Fill), style.MaxHeight(280)).Children(func() {
				ui.Column().Style(style.Width(style.Fill)).Children(func() {
					for _, p := range packages {
						row(p.Name, p.Version, false)
					}
				})
			})
		})
		footnote(locales.PythonPackageCount(strconv.Itoa(len(packages))))
	})
}

// hasVenv tells whether the project has an environment of its own.
func (ps *pythonSettings) hasVenv(root string) bool {
	for _, in := range ps.interpreters {
		if rel, err := filepath.Rel(root, in.Prefix); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return !ps.loaded // until the search ends, offer nothing
}

// pythonPicker is the interpreter field: Automatic, then the project's
// environments, the others and the installed Pythons.
func (a *App) pythonPicker() {
	ps := &a.settings.python
	sel := ui.SelectBase(bindFunc(a, a.pythonPath, a.choosePython))
	sel.Trigger.Label(locales.PythonInterpreter()).Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Padding(6, 10), style.Radius(8), style.Background(style.Palette.Surface), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Align(style.Center)).Children(func() {
		ui.Row().Style(style.Grow(1), style.MinWidth(0), style.Gap(8), style.Align(style.Center)).Children(func() {
			a.live(func() { pythonLabel(a.pythonChoiceLabel(a.pythonPath())) })
		})
		glyph.Draw(glyph.Chevron, 10, theme.Of().Muted).Style(style.Rotate(90))
	})
	sel.Popup(func(panel ui.Element) {
		panel.Style(style.Padding(4), style.Radius(10), style.Background(style.Palette.Background), style.BorderWidth(1), style.BorderColor(style.Palette.Border), style.Shadow(style.BoxShadow{Y: 8, Blur: 24, Color: theme.Shade(0.15)}))
		item := func(value string) {
			sel.Item(value).Label(value).Style(style.Gap(8), style.Padding(6, 10), style.Radius(6), style.Align(style.Center),
				style.Focused(style.Background(style.Palette.Accent), style.TextColor(style.Palette.AccentText))).
				Children(func() { pythonLabel(a.pythonChoiceLabel(value)) })
		}
		item("")
		for _, in := range ps.interpreters {
			item(in.Path)
		}
	})
}
