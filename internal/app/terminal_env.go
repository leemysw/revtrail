// INPUT: 设置的 Go 环境（goEnv）、项目的 Python 环境（pythonEnvironment）、终端设置的 Activate virtualenv。
// OUTPUT: withProjectEnvironment：终端在项目的 Go / Python 环境里启动；terminalInit 给 shell 的初始化脚本与给其它程序的变量。
// POS: 终端与 Go、Python 环境设置的打通，对应 GoLand 终端的 GOROOT 与 PyCharm 的 Activate virtualenv。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"os"
	"strings"

	"revtrail/internal/terminalide"
)

// withProjectEnvironment starts command in env and in the project's Go and
// Python environment.
func (a *App) withProjectEnvironment(command, env []string) ([]string, []string) {
	vars, script := a.terminalInit(env)
	return terminalide.WithInit(command, env, vars, script)
}

// terminalInit is the project's environment for a terminal: the script a
// shell runs once its startup files have (Go's variables and GOROOT/bin
// first on PATH, then the Python environment activated, prompt included),
// and the same as variables for a program, as an agent, started directly.
func (a *App) terminalInit(env []string) (vars []string, script string) {
	var lines, path []string
	export := func(kv string) {
		k, v, _ := strings.Cut(kv, "=")
		lines = append(lines, "export "+k+"="+terminalide.Quote(v))
		vars = append(vars, kv)
	}
	goVars, goBin := a.goEnv().Terminal()
	for _, kv := range goVars {
		export(kv)
	}
	if goBin != "" {
		lines = append(lines, "export PATH="+terminalide.Quote(goBin)+`"${PATH:+:$PATH}"`)
		path = append(path, goBin)
	}
	if in, ok := a.pythonEnvironment(); ok && !a.cfg.TermNoVenv {
		if act, ok := in.Activation(); ok {
			vars = append(vars, act.Vars...)
			path = append([]string{act.Bin}, path...)
			switch {
			case act.Script != "":
				lines = append(lines, ". "+terminalide.Quote(act.Script))
			case act.Conda:
				var exports []string
				for _, kv := range act.Vars {
					k, v, _ := strings.Cut(kv, "=")
					exports = append(exports, "export "+k+"="+terminalide.Quote(v))
				}
				exports = append(exports, "export PATH="+terminalide.Quote(act.Bin)+`"${PATH:+:$PATH}"`)
				lines = append(lines, "if typeset -f conda >/dev/null 2>&1; then conda activate "+terminalide.Quote(act.Prefix)+"; else "+strings.Join(exports, "; ")+"; fi")
			default:
				for _, kv := range act.Vars {
					k, v, _ := strings.Cut(kv, "=")
					lines = append(lines, "export "+k+"="+terminalide.Quote(v))
				}
				lines = append(lines, "export PATH="+terminalide.Quote(act.Bin)+`"${PATH:+:$PATH}"`)
			}
		}
	}
	if len(path) > 0 {
		base := os.Getenv("PATH")
		for _, kv := range env {
			if v, ok := strings.CutPrefix(kv, "PATH="); ok {
				base = v
			}
		}
		vars = append(vars, "PATH="+strings.Join(append(path, base), string(os.PathListSeparator)))
	}
	return vars, strings.Join(lines, "\n")
}
