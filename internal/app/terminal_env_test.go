package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A terminal starts in the project's environment, as GoLand's and
// PyCharm's do: the chosen GOROOT's go and the project's .venv come first
// on PATH even when .zshrc sets PATH, and the environment is activated.
func TestTerminalStartsInTheProjectsEnvironment(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("no zsh")
	}
	home := t.TempDir() // zsh's startup folder; HOME stays, which holds the terminal library
	t.Setenv("ZDOTDIR", home)
	os.WriteFile(filepath.Join(home, ".zshrc"), []byte("export PATH=/usr/bin:/bin\nPS1='$ '\n"), 0o644)
	root := writeTree(t, map[string]string{"main.py": "print(1)\n"})
	venv := filepath.Join(root, ".venv")
	writePythonEnv(t, venv, "3.12.4")
	os.WriteFile(filepath.Join(venv, "bin", "activate"), []byte(`export VIRTUAL_ENV=`+venv+`; export PATH="$VIRTUAL_ENV/bin:$PATH"; PS1="(.venv) $PS1"`+"\n"), 0o644)
	goroot := filepath.Join(t.TempDir(), "go1.27.5")
	writeGoSDK(t, goroot, "1.27.5")

	h := newHarness(t, root)
	h.a.cfg.TermShell = zsh
	h.a.cfg.GoRoot = goroot
	h.a.showTerminal()
	h.settle(func() bool {
		h.frame()
		return h.a.term.loadErr != nil || h.a.term.current() != nil
	})
	if err := h.a.term.loadErr; err != nil {
		t.Skip("no terminal library:", err)
	}
	p := h.a.term.current().pane
	want := "ENV " + venv + " " + goroot + " " + filepath.Join(venv, "bin") + ":" + filepath.Join(goroot, "bin") + ":/usr/bin:/bin"
	shows := func(text string) {
		t.Helper()
		// the shell's output reaches the screen without a result to wait on
		guard := time.After(time.Minute)
		for !strings.Contains(strings.ReplaceAll(p.term.Text(), "\n", ""), text) {
			select {
			case fn := <-h.q:
				fn()
			case <-time.After(10 * time.Millisecond):
			case <-guard:
				t.Fatalf("the terminal never showed %q:\n%s", text, p.term.Text())
			}
		}
	}
	shows("(.venv) $")
	p.term.Send([]byte("echo ENV $VIRTUAL_ENV $GOROOT $PATH\r"))
	shows(want)
}
