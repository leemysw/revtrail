package app

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"revtrail/internal/goenv"
)

func writeGoSDK(t *testing.T, root, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, "bin", "go"), []byte("#!/bin/sh\n"), 0o755)
	os.WriteFile(filepath.Join(root, "VERSION"), []byte("go"+version+"\n"), 0o644)
}

// The Go pane finds the SDKs on the machine, adds one picked by hand and
// chooses it as the GOROOT that gopls and Go tasks run with, and refuses
// a folder that is not one.
func TestGoSettingsChooseAnSDK(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	writeGoSDK(t, filepath.Join(home, "sdk", "go1.26.4"), "1.26.4")
	added := filepath.Join(t.TempDir(), "go-custom")
	writeGoSDK(t, added, "1.27.3")
	notSDK := t.TempDir()

	h := newHarness(t, writeTree(t, map[string]string{"a.go": "package a\n"}))
	picked := added
	h.host.pickFolder = func(string) (string, error) { return picked, nil }
	h.a.settings.pane = "go"
	st := ui.NewTester(h.a.settingsView, 900, 680)
	h.settle(func() bool { return h.a.settings.golang.loaded })
	st.Frame()
	if !slices.ContainsFunc(h.a.settings.golang.sdks, func(s goenv.SDK) bool { return s.Version == "1.26.4" }) {
		t.Fatalf("the SDK in ~/sdk was not found: %+v", h.a.settings.golang.sdks)
	}

	if err := st.Click("Add Go SDK…"); err != nil {
		t.Fatal(err)
	}
	h.settle(func() bool { return h.a.cfg.GoRoot != "" })
	st.Frame()
	if h.a.cfg.GoRoot != added || !slices.Contains(h.a.cfg.GoSDKs, added) {
		t.Fatalf("GOROOT %q, SDKs %q", h.a.cfg.GoRoot, h.a.cfg.GoSDKs)
	}
	if !st.HasText("Go 1.27.3") {
		t.Fatalf("the chosen SDK is not shown: %q", st.Texts())
	}
	env := h.a.goEnv().Environ([]string{"PATH=/usr/bin"})
	if !slices.Contains(env, "GOROOT="+added) || !slices.Contains(env, "PATH="+filepath.Join(added, "bin")+string(os.PathListSeparator)+"/usr/bin") {
		t.Fatalf("gopls and tasks would not run with the chosen SDK: %q", env)
	}

	picked = notSDK
	if err := st.Click("Add Go SDK…"); err != nil {
		t.Fatal(err)
	}
	h.settle(func() bool { return h.a.settings.golang.err != "" })
	st.Frame()
	if h.a.cfg.GoRoot != added || !st.HasText("is not a Go SDK") {
		t.Fatalf("an invalid folder was accepted: GOROOT %q, %q", h.a.cfg.GoRoot, st.Texts())
	}
}
