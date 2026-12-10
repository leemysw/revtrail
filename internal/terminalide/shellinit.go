// INPUT: 终端要运行的命令与环境、项目环境给终端的变量与初始化脚本。
// OUTPUT: WithInit：zsh / bash 在用户启动文件加载完后执行初始化脚本（激活 Python 环境、导出 Go 环境），其它程序在启动时拿到变量；Quote 给脚本用的 shell 引号。
// POS: 终端与 Go / Python 环境设置的连接处，对应 IntelliJ 终端在 shell 启动后激活 virtualenv 的做法。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package terminalide

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

// zshInit runs the user's startup files as zsh would, then, at the first
// prompt, once .zshrc and prompt themes are loaded and cannot undo it,
// the script in REVTRAIL_TERMINAL_INIT.
const zshInit = `if (( ${+REVTRAIL_INIT_ZDOTDIR} )); then
  export ZDOTDIR=$REVTRAIL_INIT_ZDOTDIR
  unset REVTRAIL_INIT_ZDOTDIR
else
  unset ZDOTDIR
fi
[[ ! -r ${ZDOTDIR-$HOME}/.zshenv ]] || source -- "${ZDOTDIR-$HOME}/.zshenv"
if [[ -o interactive && -n ${REVTRAIL_TERMINAL_INIT-} ]]; then
  typeset -g __revtrail_init=$REVTRAIL_TERMINAL_INIT
  unset REVTRAIL_TERMINAL_INIT
  __revtrail_apply() {
    add-zsh-hook -d precmd __revtrail_apply
    eval "$__revtrail_init"
    unset __revtrail_init
  }
  autoload -Uz add-zsh-hook
  add-zsh-hook precmd __revtrail_apply
fi
`

// bashInit is a login bash's startup, as IntelliJ's terminal runs it, then
// the script in REVTRAIL_TERMINAL_INIT.
const bashInit = `[ ! -r /etc/profile ] || . /etc/profile
if [ -r ~/.bash_profile ]; then . ~/.bash_profile
elif [ -r ~/.bash_login ]; then . ~/.bash_login
elif [ -r ~/.profile ]; then . ~/.profile
elif [ -r ~/.bashrc ]; then . ~/.bashrc
fi
if [ -n "${REVTRAIL_TERMINAL_INIT-}" ]; then
  __revtrail_init=$REVTRAIL_TERMINAL_INIT
  unset REVTRAIL_TERMINAL_INIT
  eval "$__revtrail_init"
  unset __revtrail_init
fi
`

var initDir = sync.OnceValues(func() (string, error) {
	dir, err := os.MkdirTemp("", "revtrail-shell-")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(dir, ".zshenv"), []byte(zshInit), 0o600); err != nil {
		return "", err
	}
	return dir, os.WriteFile(filepath.Join(dir, "bashrc"), []byte(bashInit), 0o600)
})

// WithInit starts command, a shell or a program ("" for the login shell),
// in env with the project's environment: zsh and bash run script once
// their startup files have, so that a .zshrc setting PATH keeps the
// environment's first; anything else starts with vars over env, whose
// PATH they already build on.
func WithInit(command, env, vars []string, script string) ([]string, []string) {
	if script == "" || runtime.GOOS == "windows" {
		return command, append(env[:len(env):len(env)], vars...)
	}
	shell := os.Getenv("SHELL")
	if len(command) > 0 {
		shell = command[0]
	} else if shell == "" && runtime.GOOS == "darwin" {
		shell = "/bin/zsh"
	}
	dir, err := initDir()
	if err != nil {
		return command, append(env[:len(env):len(env)], vars...)
	}
	switch filepath.Base(shell) {
	case "zsh":
		out := append(env[:len(env):len(env)], "REVTRAIL_TERMINAL_INIT="+script)
		if orig, ok := terminalSetting(env, "ZDOTDIR"); ok {
			out = append(out, "REVTRAIL_INIT_ZDOTDIR="+orig)
		}
		return command, append(out, "ZDOTDIR="+dir)
	case "bash":
		if len(command) > 1 {
			break // bash running something of its own
		}
		return []string{shell, "--rcfile", filepath.Join(dir, "bashrc"), "-i"}, append(env[:len(env):len(env)], "REVTRAIL_TERMINAL_INIT="+script)
	}
	return command, append(env[:len(env):len(env)], vars...)
}

// Quote is s for a POSIX shell, as one word.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
