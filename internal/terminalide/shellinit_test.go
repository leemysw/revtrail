package terminalide

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// A shell whose startup files set PATH still starts in the project's
// environment: the init runs after them, and the user's own startup
// folder, as a ZDOTDIR, still loads.
func TestWithInitRunsAfterTheUsersStartupFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shells")
	}
	home, zdot := t.TempDir(), t.TempDir()
	venv := filepath.Join(t.TempDir(), "it's venv")
	os.MkdirAll(filepath.Join(venv, "bin"), 0o755)
	os.WriteFile(filepath.Join(venv, "bin", "activate"), []byte(`export VIRTUAL_ENV="`+venv+`"; export PATH="$VIRTUAL_ENV/bin:$PATH"`+"\n"), 0o644)
	reset := "export PATH=/usr/bin:/bin\nexport FROM_RC=yes\n"
	os.WriteFile(filepath.Join(zdot, ".zshrc"), []byte(reset), 0o644)
	os.WriteFile(filepath.Join(home, ".bash_profile"), []byte(reset), 0o644)
	script := "export GOROOT=" + Quote("/sdk/go") + "\nexport PATH=" + Quote("/sdk/go/bin") + `"${PATH:+:$PATH}"` + "\n. " + Quote(filepath.Join(venv, "bin", "activate"))
	vars := []string{"GOROOT=/sdk/go"}

	for _, shell := range []string{"zsh", "bash"} {
		path, err := exec.LookPath(shell)
		if err != nil {
			continue
		}
		t.Run(shell, func(t *testing.T) {
			env := []string{"HOME=" + home, "ZDOTDIR=" + zdot, "PATH=/usr/bin:/bin", "TERM=dumb"}
			cmd, env := WithInit([]string{path}, env, vars, script)
			if slices.Contains(env, "GOROOT=/sdk/go") {
				t.Fatalf("a shell gets the variables before its startup files: %q", env)
			}
			args := cmd[1:]
			if shell == "zsh" {
				args = append(args, "-i")
			}
			c := exec.Command(cmd[0], args...)
			c.Env = env
			c.Stdin = strings.NewReader("echo \"RESULT $FROM_RC|$GOROOT|$VIRTUAL_ENV|$PATH\"\nexit\n")
			out, _ := c.CombinedOutput()
			// the last: an interactive bash echoes what it reads
			i := strings.LastIndex(string(out), "RESULT ")
			ok := i >= 0
			line, _, _ := strings.Cut(string(out[max(i, 0)+len("RESULT "):]), "\n")
			want := "yes|/sdk/go|" + venv + "|" + filepath.Join(venv, "bin") + ":/sdk/go/bin:/usr/bin:/bin"
			if !ok || line != want {
				t.Fatalf("got %q, want %q\n%s", line, want, out)
			}
		})
	}
}

func TestWithInitGivesProgramsTheVariables(t *testing.T) {
	cmd, env := WithInit([]string{"/usr/local/bin/claude"}, []string{"PATH=/usr/bin", "A=1"}, []string{"VIRTUAL_ENV=/v", "PATH=/v/bin:/usr/bin"}, "true")
	if cmd[0] != "/usr/local/bin/claude" || !slices.Equal(env, []string{"PATH=/usr/bin", "A=1", "VIRTUAL_ENV=/v", "PATH=/v/bin:/usr/bin"}) {
		t.Fatalf("%q %q", cmd, env)
	}
}
