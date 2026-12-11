// INPUT: Antigravity CLI 的 hooks.json 与它的 PreInvocation 钩子请求。
// OUTPUT: ConfigureAgyHook：登记 Revtrail 钩子；Server.agySelection：每轮提问第一次调用模型前注入选区。
// POS: Antigravity CLI（agy）的选区接入。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package terminalide

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
)

// agy runs PreInvocation before every model call of a turn; invocationNum
// is 0 on the call that answers the prompt just sent. The hook payload
// stays on stdin for the server, so the credential reaches curl on fd 3.
const (
	agyHookName    = "revtrail-editor-selection"
	agyHookCommand = `case "$REVTRAIL_IDE_PORT" in ''|*[!0-9]*) echo '{}'; exit 0;; esac; [ -n "$REVTRAIL_AGY_KEY" ] || { echo '{}'; exit 0; }; { printf 'Authorization: Bearer %s\n' "$REVTRAIL_AGY_KEY" | /usr/bin/curl -qfs --noproxy '*' --max-time 1 -H @- -H 'Content-Type: application/json' --data-binary @/dev/fd/3 "http://127.0.0.1:$REVTRAIL_IDE_PORT/agy/selection"; } 3<&0 || echo '{}'`
)

func agyHook() json.RawMessage {
	handler := map[string]any{"type": "command", "command": agyHookCommand, "timeout": 2}
	hook, _ := json.Marshal(map[string]any{"PreInvocation": []any{handler}})
	return hook
}

func agyHooksPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".gemini", "config", "hooks.json"), nil
}

// ConfigureAgyHook adds or removes only Revtrail's entry in the user's
// global Antigravity hooks.
func ConfigureAgyHook(install bool) error {
	path, err := agyHooksPath()
	if err != nil {
		return err
	}
	doc, err := readHooks(path, install)
	if doc == nil || err != nil {
		return err
	}
	if install == isAgyHook(doc[agyHookName]) {
		return nil
	}
	if install {
		doc[agyHookName] = agyHook()
	} else {
		delete(doc, agyHookName)
	}
	return writeHooks(path, doc)
}

func isAgyHook(raw json.RawMessage) bool {
	var obj map[string]any
	if json.Unmarshal(raw, &obj) != nil {
		return false
	}
	b, _ := json.Marshal(obj)
	return bytes.Equal(b, agyHook())
}

func hasAgyHook() bool {
	path, err := agyHooksPath()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	var doc jsonObject
	return json.Unmarshal(data, &doc) == nil && isAgyHook(doc[agyHookName])
}

func (s *Server) agySelection(w http.ResponseWriter, r *http.Request) {
	if !s.hookAuthorized(w, r) {
		return
	}
	var in struct {
		InvocationNum *int `json:"invocationNum"`
	}
	json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&in)
	out := map[string]any{}
	if in.InvocationNum != nil && *in.InvocationNum == 0 {
		if context := s.selectionContext(); context != "" {
			out["injectSteps"] = []any{map[string]any{"systemMessage": map[string]string{"systemMessage": context}}}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(out)
}
