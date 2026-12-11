package terminalide

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestAgyHookInjectsSelectionOnTheFirstCallOfATurn(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("agy hook is a POSIX shell command")
	}
	if _, err := os.Stat("/usr/bin/curl"); err != nil {
		t.Skip("no /usr/bin/curl")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", t.TempDir())
	t.Setenv("CODEX_HOME", t.TempDir())
	hooks := filepath.Join(home, ".gemini", "config", "hooks.json")
	if err := os.MkdirAll(filepath.Dir(hooks), 0700); err != nil {
		t.Fatal(err)
	}
	mine := `{"my-linter": {"PostToolUse": [{"matcher": "run_command", "hooks": [{"command": "lint"}]}]}}`
	if err := os.WriteFile(hooks, []byte(mine), 0600); err != nil {
		t.Fatal(err)
	}
	if err := ConfigureAgyHook(true); err != nil {
		t.Fatal(err)
	}
	if !hasAgyHook() {
		t.Fatal("hook not installed")
	}

	srv, err := Start(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	srv.Update(Selection{FilePath: "/p/a.go", Text: "func main() {}"})
	_, env, err := srv.Launch(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	run := func(invocation int) string {
		t.Helper()
		cmd := exec.Command("/bin/sh", "-c", agyHookCommand)
		cmd.Env = append(os.Environ(), env...)
		cmd.Stdin = strings.NewReader(`{"hookEventName":"PreInvocation","invocationNum":` + string(rune('0'+invocation)) + `}`)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("hook: %v", err)
		}
		return string(out)
	}
	var first struct {
		InjectSteps []struct {
			SystemMessage struct{ SystemMessage string } `json:"systemMessage"`
		} `json:"injectSteps"`
	}
	if err := json.Unmarshal([]byte(run(0)), &first); err != nil || len(first.InjectSteps) != 1 ||
		!strings.Contains(first.InjectSteps[0].SystemMessage.SystemMessage, `"text":"func main() {}"`) {
		t.Fatalf("first call of a turn = %+v, %v; want the selection injected", first, err)
	}
	if got := strings.TrimSpace(run(1)); got != "{}" {
		t.Fatalf("later call of the turn = %s, want {}", got)
	}

	if err := ConfigureAgyHook(false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(hooks)
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil || len(doc) != 1 || doc["my-linter"] == nil {
		t.Fatalf("after uninstall hooks.json = %s, want only the user's hook", data)
	}
}
