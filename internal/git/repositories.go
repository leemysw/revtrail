// INPUT: 工作区目录。
// OUTPUT: Roots：工作区内的 git 仓库根。
// POS: 多仓库发现。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package git

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"revtrail/internal/workspace"
)

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
	}
	return a == b
}

// Roots includes the enclosing worktree as well as nested repositories. A .git
// file is a marker too (submodules and linked worktrees). Hidden folders
// and vendor are not searched, as IntelliJ's root detector.
func Roots(ctx context.Context, dir string) []string {
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		dir = resolved
	}
	var roots []string
	if out, err := Command(ctx, dir, "rev-parse", "--show-toplevel"); err == nil {
		roots = append(roots, filepath.FromSlash(strings.TrimSpace(string(out))))
	}
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return fs.SkipAll
		}
		if err != nil {
			return nil
		}
		if path != dir && d.Name() == ".git" {
			root := filepath.Dir(path)
			if !slices.ContainsFunc(roots, func(existing string) bool { return samePath(existing, root) }) && d.Type()&os.ModeSymlink == 0 {
				if out, err := Command(ctx, root, "rev-parse", "--show-toplevel"); err == nil && samePath(filepath.FromSlash(strings.TrimSpace(string(out))), root) {
					roots = append(roots, root)
				}
			}
			if d.IsDir() {
				return fs.SkipDir
			}
		}
		// IntelliJ's vcs.root.detector.ignore.pattern, [.].*|vendor: no
		// repository is looked for in hidden folders or vendor.
		if path != dir && d.IsDir() && (workspace.Ignored(d.Name()) || strings.HasPrefix(d.Name(), ".") || d.Name() == "vendor") {
			return fs.SkipDir
		}
		return nil
	})
	return roots
}
