// INPUT: 本机文件系统上的 Go 安装、PATH 上的 go、用户在设置里选的 GOROOT / GOPATH / 环境变量。
// OUTPUT: SDK（根目录与版本）、Inspect 校验目录、Discover 列出本机 SDK、System 读 PATH 上 go 的 GOROOT / GOPATH，Settings.Environ / Go 给子进程的环境与 go 命令，Settings.Terminal 给终端导出的变量。
// POS: Go 环境管理（对应 GoLand 的 GOROOT / GOPATH / Go Modules 设置）的领域层；gopls、go 任务与托管 gopls 安装都经它拿环境。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package goenv

import (
	"bufio"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// SDK is a Go installation: its GOROOT and the version it reports, as
// "1.27.3".
type SDK struct {
	Root, Version string
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// Inspect reads the Go installation at root: one with a bin/go and a
// VERSION file, as every release and toolchain module has.
func Inspect(root string) (SDK, error) {
	root = filepath.Clean(root)
	if fi, err := os.Stat(filepath.Join(root, "bin", exe("go"))); err != nil || fi.IsDir() {
		return SDK{}, errors.New("not a Go SDK: no bin/go in " + root)
	}
	f, err := os.Open(filepath.Join(root, "VERSION"))
	if err != nil {
		return SDK{}, errors.New("not a Go SDK: no VERSION in " + root)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	if !sc.Scan() {
		return SDK{}, errors.New("not a Go SDK: empty VERSION in " + root)
	}
	v := strings.TrimSpace(sc.Text())
	if !strings.HasPrefix(v, "go") {
		return SDK{}, errors.New("not a Go SDK: VERSION reads " + v)
	}
	return SDK{Root: root, Version: strings.TrimPrefix(v, "go")}, nil
}

// candidates are where Go installations live: GoLand's downloads in ~/sdk,
// the toolchains the go command downloads, Homebrew's, the official
// installer's, and those of goenv, gvm and asdf.
func candidates(home, gopath string) []string {
	var globs []string
	if home != "" {
		globs = append(globs,
			filepath.Join(home, "sdk", "go*"),
			filepath.Join(home, "go", "go*"),
			filepath.Join(home, ".goenv", "versions", "*"),
			filepath.Join(home, ".gvm", "gos", "*"),
			filepath.Join(home, ".asdf", "installs", "golang", "*", "go"),
			filepath.Join(home, ".local", "share", "mise", "installs", "go", "*"),
		)
	}
	if gopath != "" {
		globs = append(globs, filepath.Join(gopath, "pkg", "mod", "golang.org", "toolchain@*"))
	}
	switch runtime.GOOS {
	case "windows":
		globs = append(globs, `C:\Program Files\Go`, `C:\Go`)
	default:
		globs = append(globs, "/usr/local/go", "/usr/lib/go", "/usr/lib/go-*", "/opt/homebrew/Cellar/go/*/libexec",
			"/usr/local/Cellar/go/*/libexec", "/opt/homebrew/Cellar/go@*/*/libexec", "/snap/go/current")
	}
	var out []string
	for _, g := range globs {
		ms, _ := filepath.Glob(g)
		out = append(out, ms...)
	}
	return out
}

// Discover lists the Go installations on this machine, along with those
// in extra, newest first, each once.
func Discover(home, gopath string, extra ...string) []SDK {
	seen := map[string]bool{}
	var out []SDK
	for _, root := range append(slices.Clone(extra), candidates(home, gopath)...) {
		sdk, err := Inspect(root)
		if err != nil {
			continue
		}
		key := sdk.Root
		if real, err := filepath.EvalSymlinks(key); err == nil {
			key = real
		}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, sdk)
	}
	slices.SortStableFunc(out, func(a, b SDK) int { return compareVersions(b.Version, a.Version) })
	return out
}

// compareVersions orders Go versions: 1.27.3 after 1.27rc1 after 1.26.10.
func compareVersions(a, b string) int {
	pa, pb := versionParts(a), versionParts(b)
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// versionParts are a version's numbers; a prerelease, as rc1, counts below
// its release.
func versionParts(v string) []int {
	var out []int
	n, digits := 0, false
	for _, r := range v {
		switch {
		case r >= '0' && r <= '9':
			n, digits = n*10+int(r-'0'), true
		case r == '.':
			out = append(out, n)
			n, digits = 0, false
		default:
			if digits {
				out = append(out, n)
			}
			return append(out, -1)
		}
	}
	if digits {
		out = append(out, n)
	}
	return out
}

// System is what the go command on PATH uses, its GOROOT and GOPATH, as
// `go env` reports them; empty when there is no go command.
func System(ctx context.Context) (goroot, gopath string) {
	gocmd, err := exec.LookPath("go")
	if err != nil {
		return "", ""
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, gocmd, "env", "GOROOT", "GOPATH").Output()
	if err != nil {
		return "", ""
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 2 {
		return "", ""
	}
	return strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1])
}

// Settings are the Go environment chosen in Settings: a GOROOT, a GOPATH
// and further variables (GOPROXY, GOPRIVATE, GOFLAGS…), each empty for
// the system's.
type Settings struct {
	GOROOT, GOPATH string
	Env            []string
}

// Environ is base with the settings over it: GOROOT and its bin first on
// PATH, GOPATH, then the variables.
func (s Settings) Environ(base []string) []string {
	env := slices.Clone(base)
	same := func(a, b string) bool {
		if runtime.GOOS == "windows" {
			return strings.EqualFold(a, b)
		}
		return a == b
	}
	set := func(k, v string) {
		for i, kv := range env {
			if name, _, ok := strings.Cut(kv, "="); ok && same(name, k) {
				env[i] = k + "=" + v
				return
			}
		}
		env = append(env, k+"="+v)
	}
	get := func(k string) string {
		for _, kv := range slices.Backward(env) {
			if name, v, ok := strings.Cut(kv, "="); ok && same(name, k) {
				return v
			}
		}
		return ""
	}
	if s.GOROOT != "" {
		set("GOROOT", s.GOROOT)
		bin := filepath.Join(s.GOROOT, "bin")
		if p := get("PATH"); p != "" {
			set("PATH", bin+string(os.PathListSeparator)+p)
		} else {
			set("PATH", bin)
		}
	}
	if s.GOPATH != "" {
		set("GOPATH", s.GOPATH)
	}
	for _, kv := range s.Env {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.TrimSpace(k) != "" {
			set(strings.TrimSpace(k), v)
		}
	}
	return env
}

// Terminal is what a terminal exports to work in the settings: the
// variables, and the folder to put first on PATH ("" for none).
func (s Settings) Terminal() (vars []string, bin string) {
	if s.GOROOT != "" {
		vars, bin = append(vars, "GOROOT="+s.GOROOT), filepath.Join(s.GOROOT, "bin")
	}
	if s.GOPATH != "" {
		vars = append(vars, "GOPATH="+s.GOPATH)
	}
	for _, kv := range s.Env {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.TrimSpace(k) != "" {
			vars = append(vars, strings.TrimSpace(k)+"="+v)
		}
	}
	return vars, bin
}

// Go is the go command to run: the chosen GOROOT's, else the one on PATH.
func (s Settings) Go() (string, error) {
	if s.GOROOT != "" {
		p := filepath.Join(s.GOROOT, "bin", exe("go"))
		if _, err := os.Stat(p); err != nil {
			return "", errors.New("the GOROOT chosen in Settings has no go command: " + s.GOROOT)
		}
		return p, nil
	}
	return exec.LookPath("go")
}
