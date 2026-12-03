package languages

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTypeScriptLanguage(t *testing.T) {
	cases := map[string]string{
		"a.ts":   "typescript",
		"a.tsx":  "typescriptreact",
		"a.d.ts": "typescript", // the last extension decides
		"a.js":   "javascript",
		"a.mjs":  "javascript",
		"a.cjs":  "javascript",
		"a.jsx":  "javascriptreact",
		"a.go":   "",
		"noext":  "",
	}
	for name, want := range cases {
		if got := TypeScriptLanguage(name); got != want {
			t.Errorf("TypeScriptLanguage(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestFindGoplsPrefersTheEnvironment(t *testing.T) {
	root := t.TempDir()
	bin := t.TempDir() // outside the workspace, which never lends its own gopls
	fake := filepath.Join(bin, "gopls")
	if runtime.GOOS == "windows" {
		fake += ".exe"
	}
	if err := os.WriteFile(fake, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVTRAIL_GOPLS", fake)
	got, err := FindGopls(root)
	if err != nil {
		t.Fatal(err)
	}
	if got != fake {
		t.Fatalf("FindGopls = %q, want %q", got, fake)
	}
}

func TestFindGoplsSaysWhenThereIsNone(t *testing.T) {
	// A workspace never lends its own gopls, and with nothing on the
	// caller's PATH the search fails with what to install.
	root := t.TempDir()
	name := "gopls"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	if err := os.WriteFile(filepath.Join(root, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVTRAIL_GOPLS", "")
	t.Setenv("GOBIN", "")
	t.Setenv("GOPATH", "")
	t.Setenv("PATH", t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if got, err := FindGopls(root); err == nil {
		t.Fatalf("FindGopls found %q in the workspace", got)
	}
}

func TestManagedTypeScriptPaths(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)
	t.Setenv("APPDATA", dir)
	managed := ManagedTypeScriptDir()
	if managed == "" {
		t.Fatal("no managed folder")
	}
	configDir := dir
	if runtime.GOOS == "darwin" {
		configDir = filepath.Join(dir, "Library", "Application Support")
	}
	if want := filepath.Join(configDir, "Revtrail", "language-servers", "tsrs"); managed != want {
		t.Fatalf("ManagedTypeScriptDir = %q, want %q", managed, want)
	}
	if entry := ManagedTypeScriptEntry(); entry != filepath.Join(managed, "node_modules", "tsrs", "bin", "tsrs") {
		t.Fatalf("ManagedTypeScriptEntry = %q", entry)
	}
	if ManagedTypeScriptExists() || ManagedTypeScriptInstalled() {
		t.Fatal("an installation that is not there is reported")
	}
	if err := os.MkdirAll(managed, 0o700); err != nil {
		t.Fatal(err)
	}
	if !ManagedTypeScriptExists() {
		t.Fatal("the folder exists but is not reported")
	}
	if ManagedTypeScriptInstalled() {
		t.Fatal("a folder without the server is reported as installed")
	}
}

func TestPythonLanguageAndFindTy(t *testing.T) {
	for name, want := range map[string]string{
		"main.py":   "python",
		"types.pyi": "python",
		"APP.PY":    "python",
		"a.go":      "",
		"a.ts":      "",
	} {
		if got := PythonLanguage(name); got != want {
			t.Errorf("PythonLanguage(%q) = %q, want %q", name, got, want)
		}
	}

	root := t.TempDir()
	bin := t.TempDir()
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	// Never execute a ty inside the workspace.
	if err := os.WriteFile(filepath.Join(root, "ty"+ext), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVTRAIL_TY", "")
	t.Setenv("PATH", root)
	if got, err := FindTy(root); err == nil {
		t.Fatalf("FindTy used workspace binary %q", got)
	}

	// Managed copy wins over PATH; $REVTRAIL_TY wins over managed.
	managed := filepath.Join(bin, "managed-ty"+ext)
	if err := os.WriteFile(managed, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := FindTy(root, managed); err != nil || got != managed {
		t.Fatalf("FindTy(managed) = %q, %v; want %q", got, err, managed)
	}
	envBin := filepath.Join(bin, "env-ty"+ext)
	if err := os.WriteFile(envBin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("REVTRAIL_TY", envBin)
	if got, err := FindTy(root, managed); err != nil || got != envBin {
		t.Fatalf("FindTy(env) = %q, %v; want %q", got, err, envBin)
	}
}
