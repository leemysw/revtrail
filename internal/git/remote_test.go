package git

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestWebURL(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:example/revtrail.git":       "https://github.com/example/revtrail",
		"https://github.com/example/revtrail.git\n": "https://github.com/example/revtrail",
		"ssh://git@gitlab.com/group/sub/repo":       "https://gitlab.com/group/sub/repo",
		"https://user@github.com/o/r":               "https://github.com/o/r",
		"/srv/git/repo.git":                         "",
		"file:///srv/git/repo.git":                  "",
	} {
		if got := WebURL(in); got != want {
			t.Errorf("WebURL(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestTracking(t *testing.T) {
	root, run := newRepo(t)
	ctx := context.Background()
	write(t, root, "a", "a\n")
	run("add", "a")
	run("commit", "-qm", "first")
	if snap, err := ReadSnapshot(ctx, root); err != nil || snap.Upstream != "" {
		t.Fatalf("upstream without one: %q (%v)", snap.Upstream, err)
	}
	run("remote", "add", "origin", "https://example.com/r.git")
	run("update-ref", "refs/remotes/origin/main", "HEAD")
	run("branch", "--set-upstream-to=origin/main")
	run("commit", "-qm", "second", "--allow-empty")
	snap, err := ReadSnapshot(ctx, root)
	if err != nil || snap.Upstream != "origin/main" || snap.Ahead != 1 || snap.Behind != 0 {
		t.Fatalf("tracking %q ↑%d ↓%d (%v)", snap.Upstream, snap.Ahead, snap.Behind, err)
	}
}

func TestManageRemotes(t *testing.T) {
	root, _ := newRepo(t)
	ctx := context.Background()
	if list, err := RemoteList(ctx, root); err != nil || len(list) != 0 {
		t.Fatalf("a new repository's remotes: %v, %v", list, err)
	}
	if err := AddRemote(ctx, root, "upstream", "https://example.com/up.git"); err != nil {
		t.Fatal(err)
	}
	if err := AddRemote(ctx, root, "origin", "git@example.com:me/r.git"); err != nil {
		t.Fatal(err)
	}
	if err := AddRemote(ctx, root, "origin", "https://example.com/other.git"); err == nil {
		t.Fatal("added a remote whose name is taken")
	}
	list, err := RemoteList(ctx, root)
	want := []Remote{{"origin", "git@example.com:me/r.git"}, {"upstream", "https://example.com/up.git"}}
	if err != nil || !slices.Equal(list, want) {
		t.Fatalf("remotes %v, %v; want %v", list, err, want)
	}
	if err := EditRemote(ctx, root, "upstream", "fork", "https://example.com/fork.git"); err != nil {
		t.Fatal(err)
	}
	if err := EditRemote(ctx, root, "origin", "origin", "https://example.com/r.git"); err != nil {
		t.Fatal(err)
	}
	if err := RemoveRemote(ctx, root, "fork"); err != nil {
		t.Fatal(err)
	}
	list, err = RemoteList(ctx, root)
	if want := []Remote{{"origin", "https://example.com/r.git"}}; err != nil || !slices.Equal(list, want) {
		t.Fatalf("after edit and remove: %v, %v; want %v", list, err, want)
	}
	if _, err := RemoteList(ctx, t.TempDir()); err == nil {
		t.Fatal("listed the remotes of a folder outside a repository")
	}
}

func TestCloneAndAdd(t *testing.T) {
	src, run := newRepo(t)
	ctx := context.Background()
	write(t, src, "a", "a\n")
	run("add", "a")
	run("commit", "-qm", "first")
	dir := filepath.Join(t.TempDir(), "nested", CloneName(src+"/.git/"))
	if filepath.Base(dir) != filepath.Base(src) {
		t.Fatalf("clone name %q, want %q", filepath.Base(dir), filepath.Base(src))
	}
	if err := Clone(ctx, src, dir); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "a")); err != nil || string(b) != "a\n" {
		t.Fatalf("cloned file %q, %v", b, err)
	}
	if list, _ := RemoteList(ctx, dir); len(list) != 1 || list[0].Name != "origin" {
		t.Fatalf("the clone's remotes: %v", list)
	}
	if err := Clone(ctx, src, dir); err == nil {
		t.Fatal("cloned into a folder that is not empty")
	}
	write(t, dir, "b", "b\n")
	if err := Add(ctx, dir, "b"); err != nil {
		t.Fatal(err)
	}
	snap, err := ReadSnapshot(ctx, dir)
	changes := snap.Changes
	if err != nil || len(changes) != 1 || changes[0].Path != "b" || changes[0].Status() != 'A' {
		t.Fatalf("after Add: %+v, %v", changes, err)
	}
}

func TestCloneName(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:leemysw/revtrail.git": "revtrail",
		"https://github.com/o/r.git/":         "r",
		"https://example.com/group/project":   "project",
		"/srv/git/repo.git":                   "repo",
		"host:repo":                           "repo",
	} {
		if got := CloneName(in); got != want {
			t.Errorf("CloneName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestFetchOptionsLSRemoteShallowAndStoreHelper(t *testing.T) {
	ctx := context.Background()
	bare := t.TempDir()
	if _, err := Command(ctx, bare, "init", "-q", "--bare", "-b", "main"); err != nil {
		t.Fatal(err)
	}
	src, runSrc := newRepo(t)
	write(t, src, "a.txt", "v1\n")
	runSrc("add", ".")
	runSrc("commit", "-qm", "c1")
	write(t, src, "a.txt", "v2\n")
	runSrc("commit", "-qam", "c2")
	runSrc("remote", "add", "origin", bare)
	runSrc("push", "-qu", "origin", "main")
	runSrc("checkout", "-qb", "stale")
	runSrc("push", "-qu", "origin", "stale")
	runSrc("checkout", "-q", "main")

	// Shallow clone via file:// URL so git honors --depth=1 locally.
	shallowDir := filepath.Join(t.TempDir(), "shallow")
	if _, err := Command(ctx, filepath.Dir(shallowDir), "clone", "-q", "--depth=1", "--no-single-branch", "file://"+filepath.ToSlash(bare), shallowDir); err != nil {
		t.Fatal(err)
	}
	if !IsShallow(shallowDir) {
		t.Fatal("IsShallow returned false for shallow clone")
	}
	if err := Unshallow(ctx, shallowDir); err != nil {
		t.Fatalf("Unshallow: %v", err)
	}
	if IsShallow(shallowDir) {
		t.Fatal("IsShallow still true after Unshallow")
	}

	// Delete remote branch and create a new tag + commit on src.
	runSrc("push", "-q", "origin", "--delete", "stale")
	runSrc("commit", "--allow-empty", "-qm", "c3")
	runSrc("tag", "v9.9.9")
	runSrc("push", "-q", "origin", "main", "--tags")

	// LSRemoteHeads sees the new remote commit without modifying local refs/remotes/origin/main.
	localBefore := RefHash(ctx, shallowDir, "refs/remotes/origin/main")
	heads, err := LSRemoteHeads(ctx, shallowDir, "origin", "main")
	if err != nil {
		t.Fatalf("LSRemoteHeads: %v", err)
	}
	if heads["refs/heads/main"] == "" || heads["refs/heads/main"] == localBefore {
		t.Fatalf("LSRemoteHeads = %v, localBefore=%q", heads, localBefore)
	}
	if after := RefHash(ctx, shallowDir, "refs/remotes/origin/main"); after != localBefore {
		t.Fatal("LSRemoteHeads mutated local remote-tracking ref")
	}

	// Fetch with --no-tags prunes stale branch and omits v9.9.9 tag.
	res, err := FetchWithOptions(ctx, shallowDir, FetchOptions{TagsMode: FetchTagsNone})
	if err != nil {
		t.Fatalf("FetchWithOptions(none): %v", err)
	}
	if !slices.Contains(res.Pruned, "origin/stale") {
		t.Fatalf("Pruned = %v, want origin/stale", res.Pruned)
	}
	if RefHash(ctx, shallowDir, "refs/tags/v9.9.9") != "" {
		t.Fatal("FetchTagsNone still fetched v9.9.9 tag")
	}

	// Fetch with --tags fetches v9.9.9.
	if _, err := FetchWithOptions(ctx, shallowDir, FetchOptions{TagsMode: FetchTagsAll}); err != nil {
		t.Fatalf("FetchWithOptions(all): %v", err)
	}
	if RefHash(ctx, shallowDir, "refs/tags/v9.9.9") == "" {
		t.Fatal("FetchTagsAll did not fetch v9.9.9 tag")
	}

	// UsesStoreCredentialHelper detects credential.helper=store.
	if UsesStoreCredentialHelper(ctx, shallowDir) {
		t.Fatal("UsesStoreCredentialHelper unexpectedly true before config")
	}
	if _, err := Command(ctx, shallowDir, "config", "credential.helper", "store"); err != nil {
		t.Fatal(err)
	}
	if !UsesStoreCredentialHelper(ctx, shallowDir) {
		t.Fatal("UsesStoreCredentialHelper did not detect store")
	}
}
