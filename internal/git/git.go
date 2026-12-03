// INPUT: git 可执行文件与仓库根。
// OUTPUT: Command / Network / runOutput：统一环境的 git 进程；TopLevel / ReadSnapshot / ParseStatusV2 / Head 与 Change；Add。
// POS: 本包唯一启动 git 进程的地方（arch 测试约束）。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Change is a path git status reports, with its status in the index and
// in the working tree as porcelain's two letters ('?' both for untracked).
// OldPath is where a renamed or copied path came from; both are relative
// to Root, the repository WorktreeStatus read it in.
type Change struct {
	Root          string
	Path, OldPath string
	Index, Work   byte
	Blocks        BlockSelection
}

// Command runs git in dir, without locks, prompts, pagers or pathspec
// magic, giving up after 30 seconds. Its error holds git's output.
func Command(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return run(ctx, dir, 30*time.Second, args)
}

// Network runs git in dir as Command does, for a command that talks to a
// remote: it gives up after five minutes rather than thirty seconds.
func Network(ctx context.Context, dir string, args ...string) ([]byte, error) {
	return run(ctx, dir, 5*time.Minute, args)
}

func runOutput(ctx context.Context, dir string, timeout time.Duration, args []string) (stdout, stderr []byte, err error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := command(ctx, dir, args...)
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(errBuf.String())
		if s := strings.TrimSpace(string(out)); s != "" {
			if msg == "" {
				msg = s
			} else {
				msg += "\n" + s
			}
		}
		return out, errBuf.Bytes(), fmt.Errorf("%w: %s", err, msg)
	}
	return out, errBuf.Bytes(), nil
}

func run(ctx context.Context, dir string, timeout time.Duration, args []string) ([]byte, error) {
	out, _, err := runOutput(ctx, dir, timeout, args)
	return out, err
}

// input runs git in dir with input on its standard input, and returns
// its standard output alone.
func input(ctx context.Context, dir, input string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := command(ctx, dir, args...)
	cmd.Stdin = strings.NewReader(input)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return out, fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// command is git with the environment every call shares. Messages are
// English so the errors this package recognizes read the same under any
// locale, and an editor git would open accepts its default text.
// core.quotepath=false and log.showSignature=false mirror IntelliJ's
// GitHandler so non-ASCII paths and GPG signatures never break parsing.
func command(ctx context.Context, dir string, args ...string) *exec.Cmd {
	base := []string{"-c", "core.fsmonitor=false", "-c", "core.quotepath=false", "-c", "log.showSignature=false"}
	if dir != "" {
		base = append(base, "-C", dir)
	}
	args = append(base, args...)
	cmd := exec.CommandContext(ctx, "git", args...)
	hideWindow(cmd)
	cmd.Env = append(cmd.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "GIT_LITERAL_PATHSPECS=1",
		"GIT_EDITOR=true", "LANGUAGE=en", "LC_ALL=en_US.UTF-8", "LANG=en_US.UTF-8")
	return cmd
}

// Snapshot is the repository state read in a single git status --porcelain=v2
// --branch invocation: HEAD, branch, tracking info, and working-tree changes.
type Snapshot struct {
	Head         string
	Branch       string
	Upstream     string
	UpstreamGone bool
	Ahead        int
	Behind       int
	Changes      []Change
}

// ReadSnapshot reads HEAD, current branch, upstream tracking counts, and all
// working-tree / ignored changes in one git process.
func ReadSnapshot(ctx context.Context, root string) (Snapshot, error) {
	out, err := Command(ctx, root, "status", "--porcelain=v2", "--branch", "-z", "--untracked-files=all", "--ignored=matching")
	if err != nil {
		return Snapshot{}, err
	}
	snap := ParseStatusV2(out)
	for i := range snap.Changes {
		snap.Changes[i].Root = root
	}
	return snap, nil
}

func v2Code(b byte) byte {
	if b == '.' {
		return ' '
	}
	return b
}

// ParseStatusV2 parses the output of git status --porcelain=v2 --branch -z.
func ParseStatusV2(out []byte) Snapshot {
	parts := strings.Split(string(out), "\x00")
	var snap Snapshot
	var detached, hasAB bool
	for i := 0; i < len(parts); i++ {
		p := parts[i]
		if len(p) == 0 {
			continue
		}
		switch {
		case strings.HasPrefix(p, "# branch.oid "):
			oid := strings.TrimSpace(strings.TrimPrefix(p, "# branch.oid "))
			if oid != "(initial)" {
				snap.Head = oid
			}
		case strings.HasPrefix(p, "# branch.head "):
			head := strings.TrimSpace(strings.TrimPrefix(p, "# branch.head "))
			if head == "(detached)" {
				detached = true
			} else {
				snap.Branch = head
			}
		case strings.HasPrefix(p, "# branch.upstream "):
			snap.Upstream = strings.TrimSpace(strings.TrimPrefix(p, "# branch.upstream "))
		case strings.HasPrefix(p, "# branch.ab "):
			hasAB = true
			if fields := strings.Fields(strings.TrimPrefix(p, "# branch.ab ")); len(fields) == 2 {
				snap.Ahead, _ = strconv.Atoi(strings.TrimPrefix(fields[0], "+"))
				snap.Behind, _ = strconv.Atoi(strings.TrimPrefix(fields[1], "-"))
			}
		case strings.HasPrefix(p, "1 "):
			fields := strings.SplitN(p, " ", 9)
			if len(fields) == 9 && len(fields[1]) == 2 {
				snap.Changes = append(snap.Changes, Change{
					Path:  fields[8],
					Index: v2Code(fields[1][0]),
					Work:  v2Code(fields[1][1]),
				})
			}
		case strings.HasPrefix(p, "2 "):
			fields := strings.SplitN(p, " ", 10)
			if len(fields) == 10 && len(fields[1]) == 2 {
				ch := Change{
					Path:  fields[9],
					Index: v2Code(fields[1][0]),
					Work:  v2Code(fields[1][1]),
				}
				if i+1 < len(parts) {
					i++
					ch.OldPath = parts[i]
				}
				snap.Changes = append(snap.Changes, ch)
			}
		case strings.HasPrefix(p, "u "):
			fields := strings.SplitN(p, " ", 11)
			if len(fields) == 11 && len(fields[1]) == 2 {
				snap.Changes = append(snap.Changes, Change{
					Path:  fields[10],
					Index: v2Code(fields[1][0]),
					Work:  v2Code(fields[1][1]),
				})
			}
		case strings.HasPrefix(p, "? ") && len(p) > 2:
			snap.Changes = append(snap.Changes, Change{Path: p[2:], Index: '?', Work: '?'})
		case strings.HasPrefix(p, "! ") && len(p) > 2:
			snap.Changes = append(snap.Changes, Change{Path: p[2:], Index: '!', Work: '!'})
		}
	}
	if snap.Upstream != "" && !hasAB && snap.Head != "" {
		snap.UpstreamGone = true
	}
	if detached && snap.Head != "" {
		if len(snap.Head) > 7 {
			snap.Branch = snap.Head[:7]
		} else {
			snap.Branch = snap.Head
		}
	}
	return snap
}

// TopLevel returns the enclosing repository root for dir.
func TopLevel(ctx context.Context, dir string) (string, error) {
	out, err := Command(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", err
	}
	return filepath.FromSlash(strings.TrimSpace(string(out))), nil
}

// Add puts paths, relative to root, under version control, as IntelliJ's
// Add: git add.
func Add(ctx context.Context, root string, paths ...string) error {
	_, err := Command(ctx, root, append([]string{"add", "--"}, paths...)...)
	return err
}

// Head returns the commit HEAD names, or "" in a repository without
// commits yet.
func Head(ctx context.Context, root string) string {
	out, err := Command(ctx, root, "rev-parse", "--verify", "--quiet", "HEAD")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// Status is the one letter a file tree shows for the change: U for
// untracked, ! for a conflict, else the working tree's letter, or the
// index's when the working tree has none.
func (ch Change) Status() byte {
	if ch.Index == '?' {
		return 'U'
	}
	if ch.Index == 'U' || ch.Work == 'U' || (ch.Index == 'A' && ch.Work == 'A') || (ch.Index == 'D' && ch.Work == 'D') {
		return '!'
	}
	if ch.Work != ' ' {
		return ch.Work
	}
	return ch.Index
}

// Blob returns the contents of path at rev.
func Blob(ctx context.Context, root, rev, path string) ([]byte, error) {
	return Command(ctx, root, "cat-file", "blob", rev+":"+path)
}

// DiscardTrackedChange restores a tracked or staged change to HEAD.
func DiscardTrackedChange(ctx context.Context, root string, ch Change) error {
	if ch.Index == 'A' || ch.Index == 'C' {
		_, err := Command(ctx, root, "rm", "--cached", "-f", "--", ch.Path)
		return err
	}
	if ch.Index == 'R' && ch.OldPath != "" {
		if _, err := Command(ctx, root, "rm", "--cached", "-f", "--", ch.Path); err != nil {
			return err
		}
		if _, err := Command(ctx, root, "cat-file", "-e", "HEAD:"+ch.Path); err != nil {
			_ = os.Remove(filepath.Join(root, filepath.FromSlash(ch.Path)))
		} else {
			if _, err := Command(ctx, root, "restore", "--source=HEAD", "--staged", "--worktree", "--", ch.Path); err != nil {
				return err
			}
		}
		_, err := Command(ctx, root, "restore", "--source=HEAD", "--staged", "--worktree", "--", ch.OldPath)
		return err
	}
	args := []string{"restore", "--source=HEAD", "--staged", "--worktree", "--", ch.Path}
	if ch.OldPath != "" {
		args = append(args, ch.OldPath)
	}
	_, err := Command(ctx, root, args...)
	return err
}
