// INPUT: REVTRAIL_TY、托管 ty 副本与 PATH。
// OUTPUT: Python 语言服务器（astral-sh/ty）的查找、启动与可恢复 Server。
// POS: Python（.py / .pyi）语言服务器的接入。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package languages

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"revtrail/internal/langserver"
	"revtrail/internal/lsp"
	"revtrail/internal/shellpath"
)

// ErrNoTy is returned when no ty executable is installed.
var ErrNoTy = errors.New("ty is not installed")

// PythonLanguage returns the LSP language identifier for Python source and
// stub files, or "" for other paths.
func PythonLanguage(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".py", ".pyi":
		return "python"
	}
	return ""
}

// FindTy locates ty: $REVTRAIL_TY, then Revtrail's managed copies (in order),
// then PATH. A binary inside the workspace is never used.
func FindTy(root string, installed ...string) (string, error) {
	var candidates []string
	if p := os.Getenv("REVTRAIL_TY"); p != "" {
		candidates = append(candidates, p)
	}
	candidates = append(candidates, installed...)
	if p, err := exec.LookPath("ty"); err == nil {
		candidates = append(candidates, p)
	}
	for _, p := range candidates {
		if validOutsideWorkspace(root, p) {
			return p, nil
		}
	}
	return "", ErrNoTy
}

// StartTy launches ty in LSP server mode (`ty server`).
func StartTy(logf func(string, ...any), installed ...string) langserver.Starter {
	return func(ctx context.Context, root string, onExit func(error)) (langserver.Client, error) {
		if err := shellpath.Wait(ctx); err != nil {
			return nil, err
		}
		path, err := FindTy(root, installed...)
		if err != nil {
			return nil, err
		}
		return startClient(ctx, root, path, []string{"server"}, logf, onExit)
	}
}

// NewPythonServer builds a recovering langserver.Server backed by ty.
func NewPythonServer(
	root string,
	start langserver.Starter,
	onState func(langserver.State, error),
	onDiagnostics func(*langserver.Server, string, langserver.Snapshot, []lsp.Diagnostic, string),
	logf func(string, ...any),
	installed ...string,
) *langserver.Server {
	find := func(r string) (string, error) { return FindTy(r, installed...) }
	return newRecoveringServer("ty", root, start, PythonLanguage, ErrNoTy, find, onState, onDiagnostics, logf)
}
