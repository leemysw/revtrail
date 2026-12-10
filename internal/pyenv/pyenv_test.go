package pyenv

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func write(t *testing.T, p, text string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), mode); err != nil {
		t.Fatal(err)
	}
}

// fakeVenv makes a virtual environment as venv does, with packages.
func fakeVenv(t *testing.T, dir, version string, packages ...string) {
	write(t, filepath.Join(dir, "pyvenv.cfg"), "home = /nowhere/bin\ninclude-system-site-packages = false\nversion = "+version+"\n", 0o644)
	write(t, filepath.Join(dir, "bin", "python3"), "#!/bin/sh\nexit 1\n", 0o755)
	for _, p := range packages {
		os.MkdirAll(filepath.Join(dir, "lib", "python3.12", "site-packages", p), 0o755)
	}
}

func TestInspectReadsEnvironmentsWithoutRunningThem(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("unix layout")
	}
	dir := filepath.Join(t.TempDir(), ".venv")
	fakeVenv(t, dir, "3.12.4", "requests-2.31.0.dist-info", "urllib3-2.2.1.dist-info", "six-1.16.0-py3.12.egg-info", "requests", "__pycache__")
	in, err := Inspect(dir)
	if err != nil || in.Kind != Virtualenv || in.Version != "3.12.4" || in.Name() != ".venv" || in.Path != filepath.Join(dir, "bin", "python3") {
		t.Fatalf("Inspect = %+v, %v", in, err)
	}
	if got, _ := Inspect(filepath.Join(dir, "bin")); got != in {
		t.Fatalf("the bin folder inspects as %+v", got)
	}
	want := []Package{{"requests", "2.31.0"}, {"six", "1.16.0"}, {"urllib3", "2.2.1"}}
	if got := in.Packages(); !slices.Equal(got, want) {
		t.Fatalf("Packages = %v, want %v", got, want)
	}
	os.WriteFile(filepath.Join(dir, "bin", "activate"), nil, 0o644)
	act, ok := in.Activation()
	if !ok || !slices.Contains(act.Vars, "VIRTUAL_ENV="+dir) || act.Bin != filepath.Join(dir, "bin") || act.Script != filepath.Join(dir, "bin", "activate") {
		t.Fatalf("Activation = %+v, %v", act, ok)
	}

	conda := filepath.Join(t.TempDir(), "envs", "ml")
	write(t, filepath.Join(conda, "conda-meta", "python-3.11.9-h99e199e_0.json"), "{}", 0o644)
	write(t, filepath.Join(conda, "bin", "python3"), "#!/bin/sh\nexit 1\n", 0o755)
	if in, err := Inspect(conda); err != nil || in.Kind != Conda || in.Version != "3.11.9" || in.Name() != "ml" {
		t.Fatalf("conda Inspect = %+v, %v", in, err)
	}
	if _, err := Inspect(t.TempDir()); err == nil {
		t.Fatal("an empty folder inspects as an interpreter")
	}
}

func TestDiscoverPutsTheProjectFirstAndNeverRunsItsCode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixtures")
	}
	home, root := t.TempDir(), t.TempDir()
	fakeVenv(t, filepath.Join(root, ".venv"), "3.13.1")
	fakeVenv(t, filepath.Join(home, ".virtualenvs", "tools"), "3.11.2")
	system := filepath.Join(home, ".pyenv", "versions", "3.10.14", "bin", "python3")
	write(t, system, "#!/bin/sh\necho 3.10.14\n", 0o755)
	ran := filepath.Join(t.TempDir(), "ran")
	trap := filepath.Join(root, "tools", "python3") // the project's, not an environment
	write(t, trap, "#!/bin/sh\ntouch "+ran+"\necho 3.99.0\n", 0o755)
	t.Setenv("PATH", filepath.Dir(trap))

	got := Discover(home, root, trap)
	var versions []string
	for _, in := range got {
		versions = append(versions, in.Version)
	}
	// the machine's own Pythons come after, among the installed ones
	if len(got) < 3 || !slices.Equal(versions[:2], []string{"3.13.1", "3.11.2"}) || !slices.Contains(versions[2:], "3.10.14") || slices.Contains(versions, "3.99.0") {
		t.Fatalf("Discover = %v", versions)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("Discover ran a python the project ships")
	}
	if in, ok := Project(root); !ok || in.Version != "3.13.1" {
		t.Fatalf("Project = %+v, %v", in, ok)
	}
}
