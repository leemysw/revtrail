// INPUT: 本机文件系统上的 Python 解释器与环境（项目 .venv、virtualenv、conda、pyenv、uv、Homebrew 等）与 PATH。
// OUTPUT: Interpreter（解释器、版本、类别、环境目录）、Inspect 校验、Environment 只读文件认环境、Discover 列出本机解释器、Packages 读环境里装的包、CreateVenv 新建虚拟环境、Activation 给终端的激活方式（变量、PATH、activate 脚本）。
// POS: Python 环境管理（对应 PyCharm 的 Python Interpreter 设置）的领域层；ty 与终端经它拿项目所用的环境。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package pyenv

import (
	"bufio"
	"cmp"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Kind is what an interpreter belongs to, as PyCharm's interpreter types.
type Kind string

const (
	System     Kind = "system"     // an installed Python: python.org, Homebrew, pyenv, uv…
	Virtualenv Kind = "virtualenv" // a venv / virtualenv, with a pyvenv.cfg
	Conda      Kind = "conda"      // a conda environment, with a conda-meta
)

// Interpreter is a Python interpreter and the environment it runs in.
type Interpreter struct {
	Path    string // the python executable
	Version string // as "3.12.4"; "" when unknown
	Kind    Kind
	Prefix  string // the environment's folder, its sys.prefix
}

// Name is how PyCharm tags an environment: its folder's name, as ".venv";
// "" for a system interpreter.
func (i Interpreter) Name() string {
	if i.Kind == System {
		return ""
	}
	return filepath.Base(i.Prefix)
}

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// executable is the python of the environment or bin folder dir.
func executable(dir string) string {
	for _, rel := range []string{"bin/python3", "bin/python", "Scripts/python.exe", "python.exe", "python3", "python"} {
		if p := filepath.Join(dir, filepath.FromSlash(rel)); isFile(p) {
			return p
		}
	}
	return ""
}

var pythonName = regexp.MustCompile(`^python(3(\.\d+)?)?(\.exe)?$`)

// Inspect reads the interpreter at p: a python executable, an
// environment's folder or its bin folder. An environment's version comes
// from its files; only a system interpreter is run, to ask its version.
func Inspect(p string) (Interpreter, error) {
	in, err := locate(p)
	if err != nil || in.Kind != System {
		return in, err
	}
	if in.Version = probe(in.Path); in.Version == "" {
		return Interpreter{}, errors.New("not a working Python interpreter: " + in.Path)
	}
	return in, nil
}

// Environment is the virtual or conda environment at p, read from its
// files; false for a system interpreter or none.
func Environment(p string) (Interpreter, bool) {
	in, err := locate(p)
	return in, err == nil && in.Kind != System
}

// locate finds the interpreter at p and the environment it is in, from
// files alone: a system interpreter's version is left empty.
func locate(p string) (Interpreter, error) {
	p, err := filepath.Abs(p)
	if err != nil {
		return Interpreter{}, err
	}
	fi, err := os.Stat(p)
	if err != nil {
		return Interpreter{}, errors.New("no Python interpreter at " + p)
	}
	if fi.IsDir() {
		exe := executable(p)
		if exe == "" {
			return Interpreter{}, errors.New("no Python interpreter in " + p)
		}
		p = exe
	} else if !pythonName.MatchString(strings.ToLower(filepath.Base(p))) {
		return Interpreter{}, errors.New("not a Python interpreter: " + p)
	}
	dir := filepath.Dir(p)
	prefix := dir
	if b := strings.ToLower(filepath.Base(dir)); b == "bin" || b == "scripts" {
		prefix = filepath.Dir(dir)
	}
	in := Interpreter{Path: p, Prefix: prefix, Kind: System}
	switch {
	case isFile(filepath.Join(prefix, "pyvenv.cfg")):
		in.Kind, in.Version = Virtualenv, venvVersion(filepath.Join(prefix, "pyvenv.cfg"))
	case isDir(filepath.Join(prefix, "conda-meta")):
		in.Kind, in.Version = Conda, condaVersion(prefix)
	}
	return in, nil
}

// venvVersion is the version a pyvenv.cfg records: venv writes "version",
// virtualenv and uv "version_info".
func venvVersion(cfg string) string {
	f, err := os.Open(cfg)
	if err != nil {
		return ""
	}
	defer f.Close()
	var version string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		k, v, ok := strings.Cut(sc.Text(), "=")
		if !ok {
			continue
		}
		switch strings.TrimSpace(k) {
		case "version", "version_info":
			if version == "" {
				version = strings.TrimSpace(v)
			}
		}
	}
	// virtualenv writes 3.12.4.final.0
	if parts := strings.Split(version, "."); len(parts) > 3 {
		version = strings.Join(parts[:3], ".")
	}
	return version
}

var condaPython = regexp.MustCompile(`^python-(\d+\.\d+\.\d+)-`)

// condaVersion is the version of the python package conda installed.
func condaVersion(prefix string) string {
	ms, _ := filepath.Glob(filepath.Join(prefix, "conda-meta", "python-*.json"))
	for _, m := range ms {
		if sm := condaPython.FindStringSubmatch(filepath.Base(m)); sm != nil {
			return sm[1]
		}
	}
	return ""
}

var versionLine = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

// probe asks the interpreter its version.
func probe(p string) string {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, p, "-I", "-c", "import sys; print('%d.%d.%d' % sys.version_info[:3])")
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	v := strings.TrimSpace(string(out))
	if !versionLine.MatchString(v) {
		return ""
	}
	return v
}

// ProjectEnvironments are the folders a project keeps its environment
// in, as PyCharm detects them.
var ProjectEnvironments = []string{".venv", "venv", "env", ".virtualenv"}

// Project is the environment in the project at root, as PyCharm and ty
// find it: a virtual environment in one of ProjectEnvironments.
func Project(root string) (Interpreter, bool) {
	for _, name := range ProjectEnvironments {
		dir := filepath.Join(root, name)
		if !isFile(filepath.Join(dir, "pyvenv.cfg")) {
			continue
		}
		if in, err := Inspect(dir); err == nil {
			return in, true
		}
	}
	return Interpreter{}, false
}

// candidates are where interpreters and environments live, besides PATH.
func candidates(home string) []string {
	var globs []string
	if home != "" {
		for _, conda := range []string{"miniconda3", "anaconda3", "miniforge3", "mambaforge", "micromamba", ".conda", "opt/miniconda3", "opt/anaconda3"} {
			globs = append(globs, filepath.Join(home, conda), filepath.Join(home, conda, "envs", "*"))
		}
		globs = append(globs,
			filepath.Join(home, ".virtualenvs", "*"),
			filepath.Join(home, ".pyenv", "versions", "*"),
			filepath.Join(home, ".pyenv", "versions", "*", "envs", "*"),
			filepath.Join(home, ".local", "share", "virtualenvs", "*"),
			filepath.Join(home, "Library", "Caches", "pypoetry", "virtualenvs", "*"),
			filepath.Join(home, ".cache", "pypoetry", "virtualenvs", "*"),
			filepath.Join(home, ".local", "share", "uv", "python", "*"),
			filepath.Join(home, ".local", "share", "mise", "installs", "python", "*"),
			filepath.Join(home, ".asdf", "installs", "python", "*"),
		)
	}
	switch runtime.GOOS {
	case "windows":
		if local := os.Getenv("LOCALAPPDATA"); local != "" {
			globs = append(globs, filepath.Join(local, "Programs", "Python", "Python*"))
		}
	case "darwin":
		globs = append(globs, "/opt/homebrew/Caskroom/miniconda/base", "/opt/homebrew/Caskroom/miniconda/base/envs/*",
			"/opt/homebrew/opt/python@*/bin/python3", "/usr/local/opt/python@*/bin/python3",
			"/Library/Frameworks/Python.framework/Versions/*/bin/python3")
		// /usr/bin/python3 is a stub that asks to install the developer tools
		// when they are missing.
		if isFile("/Library/Developer/CommandLineTools/usr/bin/python3") || isFile("/Applications/Xcode.app/Contents/Developer/usr/bin/python3") {
			globs = append(globs, "/usr/bin/python3")
		}
	default:
		globs = append(globs, "/usr/bin/python3", "/usr/local/bin/python3", "/opt/conda", "/opt/conda/envs/*")
	}
	var out []string
	for _, g := range globs {
		ms, _ := filepath.Glob(g)
		out = append(out, ms...)
	}
	return out
}

// onPath are the pythons on PATH, but none inside the project at root,
// which would run code the project ships.
func onPath(root string) []string {
	var out []string
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" || within(root, dir) {
			continue
		}
		for _, name := range []string{"python3", "python"} {
			if runtime.GOOS == "windows" {
				name += ".exe"
			}
			if p := filepath.Join(dir, name); isFile(p) {
				out = append(out, p)
			}
		}
	}
	return out
}

func within(root, p string) bool {
	if root == "" {
		return false
	}
	rel, err := filepath.Rel(root, p)
	return err == nil && filepath.IsLocal(rel)
}

// Discover lists the interpreters on this machine and in the project at
// root, along with extra (added by hand): the project's environments
// first, then other environments, then installed Pythons, newest first.
func Discover(home, root string, extra ...string) []Interpreter {
	seen := map[string]bool{}
	var out []Interpreter
	add := func(in Interpreter) {
		key := filepath.Clean(in.Path)
		if in.Kind == System {
			if real, err := filepath.EvalSymlinks(key); err == nil {
				key = real
			}
		}
		if !seen[key] {
			seen[key] = true
			out = append(out, in)
		}
	}
	if root != "" {
		for _, name := range ProjectEnvironments {
			if dir := filepath.Join(root, name); isFile(filepath.Join(dir, "pyvenv.cfg")) {
				if in, err := Inspect(dir); err == nil {
					add(in)
				}
			}
		}
	}
	for _, p := range slices.Concat(extra, onPath(root), candidates(home)) {
		if within(root, p) && !isFile(filepath.Join(p, "pyvenv.cfg")) && !isFile(filepath.Join(filepath.Dir(filepath.Dir(p)), "pyvenv.cfg")) {
			continue // a project's own python runs only as a virtual environment's
		}
		if in, err := Inspect(p); err == nil {
			add(in)
		}
	}
	rank := func(in Interpreter) int {
		switch {
		case within(root, in.Prefix):
			return 0
		case in.Kind != System:
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(a, b Interpreter) int {
		if c := cmp.Compare(rank(a), rank(b)); c != 0 || rank(a) != 2 {
			return c
		}
		return compareVersions(b.Version, a.Version)
	})
	return out
}

func compareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x = atoi(pa[i])
		}
		if i < len(pb) {
			y = atoi(pb[i])
		}
		if c := cmp.Compare(x, y); c != 0 {
			return c
		}
	}
	return 0
}

func atoi(s string) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// Package is a distribution installed in an environment.
type Package struct {
	Name, Version string
}

// Packages lists what is installed in the interpreter's environment, read
// from its site-packages as pip list does, sorted by name.
func (i Interpreter) Packages() []Package {
	var sites []string
	if runtime.GOOS == "windows" {
		sites = []string{filepath.Join(i.Prefix, "Lib", "site-packages")}
	} else {
		sites, _ = filepath.Glob(filepath.Join(i.Prefix, "lib", "python3*", "site-packages"))
	}
	seen := map[string]bool{}
	var out []Package
	for _, site := range sites {
		entries, _ := os.ReadDir(site)
		for _, e := range entries {
			base, ok := strings.CutSuffix(e.Name(), ".dist-info")
			if !ok {
				if base, ok = strings.CutSuffix(e.Name(), ".egg-info"); !ok {
					continue
				}
			}
			name, version, _ := strings.Cut(base, "-")
			version, _, _ = strings.Cut(version, "-")
			if key := strings.ToLower(strings.ReplaceAll(name, "_", "-")); name != "" && !seen[key] {
				seen[key] = true
				out = append(out, Package{Name: name, Version: version})
			}
		}
	}
	slices.SortFunc(out, func(a, b Package) int { return cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// Base is the installed Python an environment was made from: the
// interpreter itself when it is one.
func (i Interpreter) Base() string {
	if i.Kind != Virtualenv {
		return i.Path
	}
	f, err := os.Open(filepath.Join(i.Prefix, "pyvenv.cfg"))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok && strings.TrimSpace(k) == "home" {
			if exe := executable(strings.TrimSpace(v)); exe != "" {
				return exe
			}
		}
	}
	return ""
}

// CreateVenv makes a virtual environment at dir with the interpreter
// base, as `python -m venv` does, and returns its interpreter.
func CreateVenv(ctx context.Context, base, dir string) (Interpreter, error) {
	out, err := exec.CommandContext(ctx, base, "-m", "venv", dir).CombinedOutput()
	if err != nil {
		if msg := strings.TrimSpace(string(out)); msg != "" {
			return Interpreter{}, errors.New(msg)
		}
		return Interpreter{}, err
	}
	return Inspect(dir)
}

// Activation is how a terminal starts in an environment, as PyCharm's
// Activate virtualenv: the variables its activate script sets, the folder
// it puts first on PATH, and the script a POSIX shell sources to activate
// it, prompt included ("" when it has none: conda's is `conda activate`).
type Activation struct {
	Vars   []string // as KEY=value
	Bin    string
	Script string
	Conda  bool // a conda environment: `conda activate Prefix` where conda's shell hook is loaded
	Prefix string
}

// Activation is how a terminal starts in the interpreter's environment;
// false for a system interpreter, which needs none.
func (i Interpreter) Activation() (Activation, bool) {
	act := Activation{Bin: filepath.Dir(i.Path), Prefix: i.Prefix}
	switch i.Kind {
	case Virtualenv:
		act.Vars = []string{"VIRTUAL_ENV=" + i.Prefix, "VIRTUAL_ENV_PROMPT=" + filepath.Base(i.Prefix)}
		if p := filepath.Join(act.Bin, "activate"); isFile(p) {
			act.Script = p
		}
	case Conda:
		act.Vars = []string{"CONDA_PREFIX=" + i.Prefix, "CONDA_DEFAULT_ENV=" + filepath.Base(i.Prefix)}
		act.Conda = true
	default:
		return Activation{}, false
	}
	return act, true
}
