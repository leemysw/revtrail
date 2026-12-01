// INPUT: 远端配置。
// OUTPUT: FetchWithOptions（含 tags 与 pruned 解析）、LSRemoteHeads、RefHash、IsShallow / Unshallow、UsesStoreCredentialHelper、UpdateSummary、WebURL；远端管理与 Clone。
// POS: 远端与托管平台链接。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package git

import (
	"context"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Refs includes names as well as targets: a push, tag or branch switch
// can change history decorations without changing HEAD.
func Refs(ctx context.Context, root string) (string, error) {
	out, err := Command(ctx, root, "for-each-ref", "--format=%(refname)%00%(objectname)%00%(symref)", "refs/heads", "refs/remotes", "refs/tags")
	return string(out), err
}

// Remotes lists the repository's remotes, origin first.
func Remotes(ctx context.Context, root string) []string {
	out, err := Command(ctx, root, "remote")
	if err != nil {
		return nil
	}
	var remotes []string
	for _, r := range strings.Fields(string(out)) {
		if r == "origin" {
			remotes = append([]string{r}, remotes...)
		} else {
			remotes = append(remotes, r)
		}
	}
	return remotes
}

// WebURL is the web page of a remote's repository, as GitHub, GitLab and
// most hosts serve it, from its fetch URL: git@github.com:o/r.git and
// https://github.com/o/r.git are both https://github.com/o/r. It is ""
// for a remote it cannot tell, as a path on disk.
func WebURL(remote string) string {
	remote = strings.TrimSpace(remote)
	if remote == "" {
		return ""
	}
	var host, path string
	if u, err := url.Parse(remote); err == nil && u.Host != "" {
		if u.Scheme != "https" && u.Scheme != "http" && u.Scheme != "ssh" && u.Scheme != "git" {
			return ""
		}
		host, path = u.Hostname(), u.Path
	} else if at := strings.Index(remote, "@"); at >= 0 && strings.Contains(remote[at:], ":") {
		// scp-like: git@host:owner/repo.git
		rest := remote[at+1:]
		i := strings.Index(rest, ":")
		host, path = rest[:i], rest[i+1:]
	} else {
		return ""
	}
	path = strings.TrimSuffix(strings.Trim(path, "/"), ".git")
	if host == "" || path == "" {
		return ""
	}
	return "https://" + host + "/" + path
}

// RemoteWebURL is the web page of the repository of remote name, or "".
func RemoteWebURL(ctx context.Context, root, name string) string {
	out, err := Command(ctx, root, "remote", "get-url", name)
	if err != nil {
		return ""
	}
	return WebURL(string(out))
}

// AddBranchRemote validates target as a branch name and registers remote at url.
func AddBranchRemote(ctx context.Context, root, target, remote, url string) error {
	if _, err := Command(ctx, root, "check-ref-format", "refs/heads/"+target); err != nil {
		return err
	}
	return AddRemote(ctx, root, remote, url)
}

// Remote is a remote's name and the URL it fetches from.
type Remote struct {
	Name, URL string
}

// RemoteList lists the remotes with their URLs, origin first, as
// IntelliJ's Git Remotes dialog.
func RemoteList(ctx context.Context, root string) ([]Remote, error) {
	if _, err := Command(ctx, root, "rev-parse", "--git-dir"); err != nil {
		return nil, err
	}
	var list []Remote
	for _, name := range Remotes(ctx, root) {
		out, err := Command(ctx, root, "remote", "get-url", "--", name)
		if err != nil {
			return nil, err
		}
		list = append(list, Remote{Name: name, URL: strings.TrimSpace(string(out))})
	}
	return list, nil
}

// AddRemote registers a remote named name at url.
func AddRemote(ctx context.Context, root, name, url string) error {
	_, err := Command(ctx, root, "remote", "add", "--", name, url)
	return err
}

// EditRemote renames the remote old to name when they differ, and points
// it at url.
func EditRemote(ctx context.Context, root, old, name, url string) error {
	if old != name {
		if _, err := Command(ctx, root, "remote", "rename", "--", old, name); err != nil {
			return err
		}
	}
	_, err := Command(ctx, root, "remote", "set-url", "--", name, url)
	return err
}

// RemoveRemote removes the remote name with its remote-tracking branches.
func RemoveRemote(ctx context.Context, root, name string) error {
	_, err := Command(ctx, root, "remote", "remove", "--", name)
	return err
}

// Clone clones the repository at url into dir, a folder that does not
// exist yet or is empty.
func Clone(ctx context.Context, url, dir string) error {
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	_, err := Network(ctx, parent, "clone", "--", url, dir)
	return err
}

// CloneName is the folder a clone of url goes to by default, as git
// names it: the last part of its path without .git.
func CloneName(url string) string {
	url = strings.TrimRight(strings.TrimSpace(url), "/\\")
	url = strings.TrimRight(strings.TrimSuffix(url, ".git"), "/\\")
	if i := strings.LastIndexAny(url, "/:\\"); i >= 0 {
		url = url[i+1:]
	}
	return url
}

// FetchTagsMode mirrors IntelliJ's GitFetchTagsMode.
const (
	FetchTagsDefault = "default"
	FetchTagsAll     = "all"
	FetchTagsNone    = "none"
)

// FetchOptions configures how FetchWithOptions talks to remotes.
type FetchOptions struct {
	TagsMode string
}

// FetchResult summarizes non-error details parsed from git fetch output.
type FetchResult struct {
	Pruned []string
}

var fetchPrunedPattern = regexp.MustCompile(`^\s*[-x]\s+\[deleted\]\s+.*->\s+(\S+)\s*$`)

// ParseFetchPruned extracts remote-tracking branch names pruned by git fetch --prune.
func ParseFetchPruned(output string) []string {
	var pruned []string
	for line := range strings.SplitSeq(output, "\n") {
		if m := fetchPrunedPattern.FindStringSubmatch(strings.TrimSuffix(line, "\r")); len(m) == 2 {
			pruned = append(pruned, m[1])
		}
	}
	return pruned
}

// FetchWithOptions updates remote-tracking branches across all remotes without
// recursing into submodules (aligned with IntelliJ's GitFetchSpec).
func FetchWithOptions(ctx context.Context, root string, opts FetchOptions) (FetchResult, error) {
	args := []string{"fetch", "--all", "--prune", "--recurse-submodules=no"}
	switch opts.TagsMode {
	case FetchTagsAll:
		args = append(args, "--tags")
	case FetchTagsNone:
		args = append(args, "--no-tags")
	}
	stdout, stderr, err := runOutput(ctx, root, 5*time.Minute, args)
	res := FetchResult{Pruned: ParseFetchPruned(string(stderr) + "\n" + string(stdout))}
	return res, err
}

// LSRemoteHeads queries a remote's branch tip hashes without downloading
// objects or touching .git/FETCH_HEAD (aligned with IntelliJ's LS_REMOTE
// incoming commit check strategy).
func LSRemoteHeads(ctx context.Context, root, remote string, branches ...string) (map[string]string, error) {
	args := []string{"ls-remote", "--heads", "--", remote}
	for _, b := range branches {
		b = strings.TrimSpace(b)
		if b == "" {
			continue
		}
		if !strings.HasPrefix(b, "refs/heads/") {
			b = "refs/heads/" + b
		}
		args = append(args, b)
	}
	out, err := Network(ctx, root, args...)
	if err != nil {
		return nil, err
	}
	res := make(map[string]string)
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		hash, ref, ok := strings.Cut(line, "\t")
		if ok && hash != "" && ref != "" {
			res[ref] = hash
		}
	}
	return res, nil
}

// RefHash resolves ref to its full commit hash, or "" when absent.
func RefHash(ctx context.Context, root, ref string) string {
	out, err := Command(ctx, root, "rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// UsesStoreCredentialHelper reports whether credential.helper is configured to
// "store", matching IntelliJ's GitFetchSupportImpl guard against parallel fetch
// contention on ~/.git-credentials.
func UsesStoreCredentialHelper(ctx context.Context, root string) bool {
	out, err := Command(ctx, root, "config", "--get", "credential.helper")
	return err == nil && strings.EqualFold(strings.TrimSpace(string(out)), "store")
}

// IsShallow reports whether root is a shallow clone by inspecting .git/shallow
// directly without spawning git.
func IsShallow(root string) bool {
	if root == "" {
		return false
	}
	gitDir := filepath.Join(root, ".git")
	fi, err := os.Stat(gitDir)
	if err != nil {
		return false
	}
	if !fi.IsDir() {
		data, err := os.ReadFile(gitDir)
		if err != nil {
			return false
		}
		line := strings.TrimSpace(string(data))
		after, ok := strings.CutPrefix(line, "gitdir:")
		if !ok {
			return false
		}
		dir := strings.TrimSpace(after)
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(root, dir)
		}
		gitDir = dir
	}
	_, err = os.Stat(filepath.Join(gitDir, "shallow"))
	return err == nil
}

// Unshallow converts a shallow clone into a complete repository.
func Unshallow(ctx context.Context, root string) error {
	_, err := Network(ctx, root, "fetch", "--unshallow", "--recurse-submodules=no")
	return err
}

// UpdateSummary is what an update brought from old to new: how many
// commits, and how many files they changed.
func UpdateSummary(ctx context.Context, root, old, new string) (commits, files int) {
	if old == "" || new == "" || old == new {
		return 0, 0
	}
	if out, err := Command(ctx, root, "rev-list", "--count", old+".."+new); err == nil {
		commits, _ = strconv.Atoi(strings.TrimSpace(string(out)))
	}
	if out, err := Command(ctx, root, "diff", "--name-only", "-z", old, new, "--"); err == nil {
		files = strings.Count(string(out), "\x00")
	}
	return commits, files
}

// HasRef reports whether ref names a commit in the repository.
func HasRef(ctx context.Context, root, ref string) bool {
	_, err := Command(ctx, root, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return err == nil
}
