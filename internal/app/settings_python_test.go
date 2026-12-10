package app

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func writePythonEnv(t *testing.T, dir, version string, packages ...string) {
	t.Helper()
	for p, text := range map[string]string{
		"pyvenv.cfg":  "home = /nowhere/bin\nversion = " + version + "\n",
		"bin/python3": "#!/bin/sh\nexit 1\n",
	} {
		p = filepath.Join(dir, filepath.FromSlash(p))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range packages {
		os.MkdirAll(filepath.Join(dir, "lib", "python3.12", "site-packages", p), 0o755)
	}
}

// The Python pane picks the project's .venv by itself and lists its
// packages; choosing another environment is kept for the project, given
// to ty and activated in new terminals.
func TestPythonSettingsChooseTheProjectsInterpreter(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix environments")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	root := writeTree(t, map[string]string{"main.py": "import requests\n"})
	writePythonEnv(t, filepath.Join(root, ".venv"), "3.12.4", "requests-2.31.0.dist-info", "urllib3-2.2.1.dist-info")
	other := filepath.Join(t.TempDir(), "ml")
	writePythonEnv(t, other, "3.11.9", "numpy-2.1.0.dist-info")

	h := newHarness(t, root)
	h.host.pickFolder = func(string) (string, error) { return other, nil }
	h.a.settings.pane = "python"
	st := ui.NewTester(h.a.settingsView, 900, 680)
	h.settle(func() bool { return h.a.settings.python.loaded })
	st.Frame()
	for _, want := range []string{"Automatic: Python 3.12.4 (.venv)", "requests", "2.31.0", "urllib3"} {
		if !st.HasText(want) {
			t.Fatalf("missing %q: %q", want, st.Texts())
		}
	}
	if st.HasText("Create .venv") {
		t.Fatal("offers a .venv to a project that has one")
	}
	if vars, _ := h.a.terminalInit(nil); !slices.Contains(vars, "VIRTUAL_ENV="+filepath.Join(root, ".venv")) {
		t.Fatalf("terminals would not start in the project's .venv: %q", vars)
	}

	if err := st.Click("Add Interpreter…"); err != nil {
		t.Fatal(err)
	}
	h.settle(func() bool { return h.a.python != "" })
	st.Frame()
	if h.a.pythonPath() != filepath.Join(other, "bin", "python3") || !st.HasText("Python 3.11.9 (ml)") || !st.HasText("numpy") {
		t.Fatalf("chosen %q: %q", h.a.pythonPath(), st.Texts())
	}
	if vars, _ := h.a.terminalInit(nil); !slices.Contains(vars, "VIRTUAL_ENV="+other) {
		t.Fatalf("terminals would not start in the chosen environment: %q", vars)
	}
	h.a.cfg.TermNoVenv = true
	if vars, script := h.a.terminalInit(nil); vars != nil || script != "" {
		t.Fatalf("Activate virtualenv off still activates: %q", vars)
	}
	h.a.saveConfig()
	if got := h.a.cfg.Workspaces[root].PythonInterpreter; got != filepath.Join(other, "bin", "python3") {
		t.Fatalf("the project keeps %q", got)
	}

	// an environment inside the project is kept relative to it
	h.a.choosePython(filepath.Join(root, ".venv", "bin", "python3"))
	h.a.saveConfig()
	if got := h.a.cfg.Workspaces[root].PythonInterpreter; got != filepath.Join(".venv", "bin", "python3") {
		t.Fatalf("the project keeps %q", got)
	}
}

// Installing a package from the terminal, or making a .venv there, is
// noticed: ty restarts to resolve imports in it and the pane lists it.
func TestPythonEnvironmentChangesFromTheTerminalAreNoticed(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix environments")
	}
	defer func(d time.Duration) { pythonWatchEvery = d }(pythonWatchEvery)
	pythonWatchEvery = 20 * time.Millisecond
	t.Setenv("HOME", t.TempDir())
	root := writeTree(t, map[string]string{"main.py": "import requests\n"})
	h := newHarness(t, root)
	h.a.settings.pane = "python"
	st := ui.NewTester(h.a.settingsView, 900, 680)
	h.settle(func() bool { return h.a.settings.python.loaded })

	epoch := h.a.langs[langPython].epoch
	venv := filepath.Join(root, ".venv")
	writePythonEnv(t, venv, "3.12.4") // uv venv
	h.settle(func() bool { return h.a.langs[langPython].epoch > epoch })
	h.settle(func() bool { st.Frame(); return h.a.settings.python.loaded })
	st.Frame()
	if !st.HasText("Automatic: Python 3.12.4 (.venv)") {
		t.Fatalf("the new .venv is not used: %q", st.Texts())
	}

	epoch = h.a.langs[langPython].epoch
	os.MkdirAll(filepath.Join(venv, "lib", "python3.12", "site-packages", "requests-2.32.3.dist-info"), 0o755) // pip install requests
	h.settle(func() bool { return h.a.langs[langPython].epoch > epoch })
	h.settle(func() bool { st.Frame(); return h.a.settings.python.loaded })
	st.Frame()
	if !st.HasText("requests") || !st.HasText("2.32.3") {
		t.Fatalf("the installed package is not listed: %q", st.Texts())
	}
}
