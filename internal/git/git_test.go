package git

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReadNewRepository(t *testing.T) {
	root := t.TempDir()
	ctx := context.Background()
	run := func(args ...string) {
		t.Helper()
		if out, err := Command(ctx, root, args...); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	run("init", "-q")
	run("config", "commit.gpgsign", "false")
	name := ":odd name\nfile"
	if runtime.GOOS == "windows" {
		name = "odd name file"
	}
	if err := os.WriteFile(filepath.Join(root, name), []byte("hello\n"), 0600); err != nil {
		t.Fatal(err)
	}
	snap, err := ReadSnapshot(ctx, root)
	if err != nil || len(snap.Changes) != 1 || snap.Changes[0].Path != name || snap.Changes[0].Index != '?' {
		t.Fatalf("untracked: %#v %v", snap.Changes, err)
	}
	run("add", "--", name)
	snap, err = ReadSnapshot(ctx, root)
	if err != nil || len(snap.Changes) != 1 || snap.Changes[0].Index != 'A' {
		t.Fatalf("staged: %#v %v", snap.Changes, err)
	}
	run("reset", "-q", "--", name)
	snap, err = ReadSnapshot(ctx, root)
	if err != nil || len(snap.Changes) != 1 || snap.Changes[0].Index != '?' {
		t.Fatalf("unstaged: %#v %v", snap.Changes, err)
	}
	if h := Head(ctx, root); h != "" {
		t.Fatalf("head without commits: %q", h)
	}
	run("add", "--", name)
	run("-c", "user.name=Revtrail", "-c", "user.email=revtrail@example.com", "commit", "-q", "-m", "first")
	first := Head(ctx, root)
	if len(first) < 40 {
		t.Fatalf("head: %q", first)
	}
	run("-c", "user.name=Revtrail", "-c", "user.email=revtrail@example.com", "commit", "-q", "--allow-empty", "-m", "second")
	if h := Head(ctx, root); h == first || len(h) < 40 {
		t.Fatalf("head after a commit: %q, was %q", h, first)
	}
}

func TestParseStatusRename(t *testing.T) {
	const unusual = ":odd name\nfile"
	got := ParseStatusV2([]byte("? " + unusual + "\x00")).Changes
	if len(got) != 1 || got[0].Path != unusual || got[0].Index != '?' {
		t.Fatalf("unusual path: %#v", got)
	}
	changes := ParseStatusV2([]byte("2 R. N... 100644 100644 100644 aaaa bbbb R100 new name\x00old name\x001 .M N... 100644 100644 100644 aaaa bbbb another\x00")).Changes
	if len(changes) != 2 || changes[0].Path != "new name" || changes[0].OldPath != "old name" || changes[1].Work != 'M' {
		t.Fatalf("changes: %#v", changes)
	}
}

func TestStatus(t *testing.T) {
	for ch, want := range map[Change]byte{
		{Index: '?', Work: '?'}: 'U',
		{Index: 'U', Work: 'U'}: '!',
		{Index: 'A', Work: 'A'}: '!',
		{Index: 'D', Work: 'D'}: '!',
		{Index: 'M', Work: 'D'}: 'D',
		{Index: 'A', Work: ' '}: 'A',
	} {
		if got := ch.Status(); got != want {
			t.Errorf("%c%c: %c, want %c", ch.Index, ch.Work, got, want)
		}
	}
}

func TestDiffFilesWithoutDirAndSeparateStderr(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(a, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b, []byte("two\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	patch, err := DiffFiles(ctx, "", a, b)
	if err != nil {
		t.Fatalf("DiffFiles with empty dir: %v", err)
	}
	if !strings.Contains(string(patch), "-one") || !strings.Contains(string(patch), "+two") {
		t.Fatalf("unexpected patch: %q", patch)
	}
	// Command must keep stderr out of stdout on success.
	root := t.TempDir()
	if _, err := Command(ctx, root, "init", "-q"); err != nil {
		t.Fatal(err)
	}
	out, err := Command(ctx, root, "-c", "advice.detachedHead=true", "rev-parse", "--show-toplevel")
	if err != nil || strings.Contains(string(out), "hint:") {
		t.Fatalf("unexpected stdout=%q err=%v", out, err)
	}
}

func TestDiscardStagedRenameAndUndoInitialCommit(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	mustGit := func(args ...string) {
		t.Helper()
		if out, err := Command(ctx, root, args...); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	mustGit("init", "-q")
	mustGit("config", "commit.gpgsign", "false")
	if err := os.WriteFile(filepath.Join(root, "a.txt"), []byte("hello\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit("add", "a.txt")
	mustGit("-c", "user.name=Test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "initial")

	// Stage a rename and discard it.
	mustGit("mv", "a.txt", "b.txt")
	snap, err := ReadSnapshot(ctx, root)
	changes := snap.Changes
	if err != nil || len(changes) != 1 || changes[0].Index != 'R' {
		t.Fatalf("staged rename status = %+v err=%v", changes, err)
	}
	if err := DiscardTrackedChange(ctx, root, changes[0]); err != nil {
		t.Fatalf("DiscardTrackedChange staged rename: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "a.txt")); err != nil {
		t.Fatalf("a.txt not restored: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "b.txt")); !os.IsNotExist(err) {
		t.Fatalf("b.txt still exists: %v", err)
	}

	// Undo the sole initial root commit.
	msg, err := UndoCommit(ctx, root)
	if err != nil || msg != "initial" {
		t.Fatalf("UndoCommit initial = %q, %v", msg, err)
	}
	if h := Head(ctx, root); h != "" {
		t.Fatalf("HEAD still exists after undoing initial commit: %q", h)
	}
}

func TestParseStatusV2(t *testing.T) {
	raw := strings.Join([]string{
		"# branch.oid 0123456789abcdef0123456789abcdef01234567",
		"# branch.head main",
		"# branch.upstream origin/main",
		"# branch.ab +3 -2",
		"1 M. N... 100644 100644 100644 aaaa bbbb dir/mod file.go",
		"2 R. N... 100644 100644 100644 aaaa bbbb R100 new name.go",
		"old name.go",
		"u UU N... 100644 100644 100644 100644 aaaa bbbb cccc conflict.go",
		"? untracked file.txt",
		"! ignored/",
		"",
	}, "\x00")
	snap := ParseStatusV2([]byte(raw))
	if snap.Head != "0123456789abcdef0123456789abcdef01234567" || snap.Branch != "main" || snap.Upstream != "origin/main" || snap.Ahead != 3 || snap.Behind != 2 {
		t.Fatalf("branch header mismatch: %+v", snap)
	}
	if len(snap.Changes) != 5 {
		t.Fatalf("got %d changes, want 5: %+v", len(snap.Changes), snap.Changes)
	}
	if snap.Changes[0].Path != "dir/mod file.go" || snap.Changes[0].Index != 'M' || snap.Changes[0].Work != ' ' {
		t.Fatalf("ordinary change: %+v", snap.Changes[0])
	}
	if snap.Changes[1].Path != "new name.go" || snap.Changes[1].OldPath != "old name.go" || snap.Changes[1].Index != 'R' {
		t.Fatalf("rename change: %+v", snap.Changes[1])
	}
	if snap.Changes[2].Path != "conflict.go" || snap.Changes[2].Status() != '!' {
		t.Fatalf("unmerged change: %+v", snap.Changes[2])
	}
	if snap.Changes[3].Path != "untracked file.txt" || snap.Changes[3].Index != '?' {
		t.Fatalf("untracked change: %+v", snap.Changes[3])
	}
	if snap.Changes[4].Path != "ignored/" || snap.Changes[4].Index != '!' {
		t.Fatalf("ignored change: %+v", snap.Changes[4])
	}

	detached := ParseStatusV2([]byte("# branch.oid abcdef1234567890\x00# branch.head (detached)\x00"))
	if detached.Branch != "abcdef1" {
		t.Fatalf("detached branch = %q, want abcdef1", detached.Branch)
	}
	gone := ParseStatusV2([]byte("# branch.oid abcdef1234567890\x00# branch.head feat\x00# branch.upstream origin/feat\x00"))
	if !gone.UpstreamGone || gone.Upstream != "origin/feat" {
		t.Fatalf("gone upstream = %+v, want UpstreamGone=true", gone)
	}
	if snap.UpstreamGone {
		t.Fatal("active upstream with # branch.ab marked UpstreamGone")
	}
}
