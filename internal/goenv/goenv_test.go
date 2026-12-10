package goenv

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func fakeSDK(t *testing.T, root, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	name := "go"
	if runtime.GOOS == "windows" {
		name = "go.exe"
	}
	os.WriteFile(filepath.Join(root, "bin", name), []byte("#!/bin/sh\n"), 0o755)
	os.WriteFile(filepath.Join(root, "VERSION"), []byte("go"+version+"\ntime 2026-01-01\n"), 0o644)
}

func TestDiscoverFindsAndOrdersSDKs(t *testing.T) {
	home := t.TempDir()
	gopath := filepath.Join(home, "go")
	fakeSDK(t, filepath.Join(home, "sdk", "go1.26.10"), "1.26.10")
	fakeSDK(t, filepath.Join(home, "sdk", "go1.27rc1"), "1.27rc1")
	fakeSDK(t, filepath.Join(gopath, "pkg", "mod", "golang.org", "toolchain@v0.0.1-go1.27.3.darwin-arm64"), "1.27.3")
	extra := filepath.Join(home, "custom")
	fakeSDK(t, extra, "1.9")
	os.MkdirAll(filepath.Join(home, "sdk", "go-broken"), 0o755)

	var got []string
	for _, s := range Discover(home, gopath, extra, extra) {
		got = append(got, s.Version)
	}
	want := []string{"1.27.3", "1.27rc1", "1.26.10", "1.9"}
	if !slices.Equal(got, want) {
		t.Fatalf("Discover = %v, want %v", got, want)
	}
	if _, err := Inspect(filepath.Join(home, "sdk", "go-broken")); err == nil {
		t.Fatal("a folder without bin/go inspects as an SDK")
	}
}

func TestEnvironPutsTheChosenSDKFirst(t *testing.T) {
	root := filepath.Join(t.TempDir(), "go1.27")
	fakeSDK(t, root, "1.27")
	s := Settings{GOROOT: root, GOPATH: "/work/gopath", Env: []string{"GOPROXY=direct", "GOFLAGS=-mod=mod", "bad"}}
	env := s.Environ([]string{"PATH=/usr/bin", "GOPROXY=https://proxy.golang.org", "HOME=/h"})
	sep := string(os.PathListSeparator)
	for _, want := range []string{"PATH=" + filepath.Join(root, "bin") + sep + "/usr/bin", "GOROOT=" + root, "GOPATH=/work/gopath", "GOPROXY=direct", "GOFLAGS=-mod=mod", "HOME=/h"} {
		if !slices.Contains(env, want) {
			t.Fatalf("Environ lacks %q: %q", want, env)
		}
	}
	if slices.Contains(env, "GOPROXY=https://proxy.golang.org") || slices.Contains(env, "bad") {
		t.Fatalf("Environ keeps an overridden or malformed variable: %q", env)
	}
	if g, err := s.Go(); err != nil || filepath.Dir(g) != filepath.Join(root, "bin") {
		t.Fatalf("Go() = %q, %v", g, err)
	}
	if env := (Settings{}).Environ([]string{"PATH=/usr/bin"}); !slices.Equal(env, []string{"PATH=/usr/bin"}) {
		t.Fatalf("empty settings change the environment: %q", env)
	}
}
