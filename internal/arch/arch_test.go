// Package arch tests the shape of the module: what lives where, and which
// package may import what. The Go compiler already refuses an import
// cycle; these rules keep the layers the design asks for, so that the tree
// does not quietly flatten back into one package.
package arch

import (
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// root is the module root, two directories up from internal/arch.
var root = filepath.Join("..", "..")

func goFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, dir))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	return names
}

// TestRootHoldsOnlyTheEntryPoint keeps the flat layout from coming back:
// the app's packages live under internal/, and the root holds app.go.
func TestRootHoldsOnlyTheEntryPoint(t *testing.T) {
	want := []string{"app.go"}
	if got := goFiles(t, "."); !slices.Equal(got, want) {
		t.Fatalf("the root holds %v, want only %v: move the package under internal/", got, want)
	}
}

// TestOnlyAppImportsTheWindowAPI keeps the app's state in one package: the
// packages under it may draw with mygo/ui, but a window, a menu, or the
// app's own event loop belongs to internal/app, through the port in
// internal/platform.
func TestOnlyAppImportsTheWindowAPI(t *testing.T) {
	for _, pkg := range internalPackages(t) {
		if pkg == "revtrail/internal/app" || pkg == "revtrail/internal/platform" {
			continue
		}
		info, err := build.ImportDir(filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(pkg, "revtrail/"))), 0)
		if err != nil {
			t.Fatalf("%s: %v", pkg, err)
		}
		for _, imp := range info.Imports {
			if imp == "github.com/egoist/mygo" {
				t.Errorf("%s imports github.com/egoist/mygo: the window API belongs to internal/app", pkg)
			}
		}
	}
}

// TestNobodyImportsApp keeps internal/app at the top of the tree: the
// packages under it are what it composes, and none of them may depend on
// it, which is what would make a cycle the next time one of them needed a
// window.
func TestNobodyImportsApp(t *testing.T) {
	for _, pkg := range internalPackages(t) {
		if pkg == "revtrail/internal/app" {
			continue
		}
		info, err := build.ImportDir(filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(pkg, "revtrail/"))), 0)
		if err != nil {
			t.Fatalf("%s: %v", pkg, err)
		}
		for _, imp := range info.Imports {
			if imp == "revtrail/internal/app" {
				t.Errorf("%s imports internal/app: the app composes its packages, not the other way round", pkg)
			}
		}
	}
}

// TestDependencyDAG enforces the layered internal dependency direction
// documented in AGENTS.md so that leaf and domain packages cannot grow
// unexpected cross-layer dependencies.
func TestDependencyDAG(t *testing.T) {
	allowed := map[string][]string{
		"revtrail/internal/annotations": {"revtrail/internal/appdir"},
		"revtrail/internal/annotui":     {"revtrail/internal/annotations", "revtrail/internal/glyph", "revtrail/internal/theme", "revtrail/internal/widget"},
		"revtrail/internal/appdir":      nil,
		"revtrail/internal/avatar":      {"revtrail/internal/appdir"},
		"revtrail/internal/cli":         nil,
		"revtrail/internal/commitai":    nil,
		"revtrail/internal/config":      {"revtrail/internal/appdir"},
		"revtrail/internal/diagram":     nil,
		"revtrail/internal/git":         {"revtrail/internal/workspace"},
		"revtrail/internal/glyph":       nil,
		"revtrail/internal/goenv":       nil,
		"revtrail/internal/pyenv":       nil,
		"revtrail/internal/hexui":       {"revtrail/internal/hexview", "revtrail/internal/theme", "revtrail/internal/widget"},
		"revtrail/internal/hexview":     nil,
		"revtrail/internal/langserver":  {"revtrail/internal/lsp", "revtrail/internal/uri"},
		"revtrail/internal/languages":   {"revtrail/internal/appdir", "revtrail/internal/goenv", "revtrail/internal/langserver", "revtrail/internal/lsp", "revtrail/internal/shellpath", "revtrail/internal/uri", "revtrail/internal/workspace"},
		"revtrail/internal/logs":        nil,
		"revtrail/internal/lsp":         nil,
		"revtrail/internal/mdview":      {"revtrail/internal/annotations", "revtrail/internal/annotui", "revtrail/internal/diagram", "revtrail/internal/glyph", "revtrail/internal/theme", "revtrail/internal/widget"},
		"revtrail/internal/mergeui":     {"revtrail/internal/git", "revtrail/internal/glyph", "revtrail/internal/theme", "revtrail/internal/widget"},
		"revtrail/internal/nav":         nil,
		"revtrail/internal/pdfui":       {"revtrail/internal/annotations", "revtrail/internal/annotui", "revtrail/internal/glyph", "revtrail/internal/platform", "revtrail/internal/theme", "revtrail/internal/widget"},
		"revtrail/internal/platform":    nil,
		"revtrail/internal/search":      {"revtrail/internal/workspace"},
		"revtrail/internal/shellpath":   nil,
		"revtrail/internal/syntax":      nil,
		"revtrail/internal/tasks":       nil,
		"revtrail/internal/terminalide": {"revtrail/internal/lsp"},
		"revtrail/internal/theme":       nil,
		"revtrail/internal/tools":       {"revtrail/internal/appdir", "revtrail/internal/goenv", "revtrail/internal/shellpath"},
		"revtrail/internal/uri":         nil,
		"revtrail/internal/widget":      {"revtrail/internal/glyph", "revtrail/internal/theme"},
		"revtrail/internal/workspace":   nil,
	}
	for _, pkg := range internalPackages(t) {
		if pkg == "revtrail/internal/app" || pkg == "revtrail/internal/arch" {
			continue
		}
		allow, ok := allowed[pkg]
		if !ok {
			t.Errorf("%s is not declared in TestDependencyDAG: add its allowed internal dependencies and update AGENTS.md", pkg)
			continue
		}
		dir := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(pkg, "revtrail/")))
		info, err := build.ImportDir(dir, 0)
		if err != nil {
			t.Fatalf("%s: %v", pkg, err)
		}
		for _, imp := range info.Imports {
			if !strings.HasPrefix(imp, "revtrail/internal/") {
				continue
			}
			if !slices.Contains(allow, imp) {
				t.Errorf("%s imports %s, which is not allowed by the dependency DAG (allowed: %v)", pkg, imp, allow)
			}
		}
	}
}

// TestDomainPackagesDoNotImportUI keeps pure domain, config, and tooling
// packages free of mygo/ui (and its subpackages like ui/editor).
func TestDomainPackagesDoNotImportUI(t *testing.T) {
	uiPackages := map[string]bool{
		"revtrail/internal/annotui":  true,
		"revtrail/internal/app":      true,
		"revtrail/internal/platform": true,
		"revtrail/internal/glyph":    true,
		"revtrail/internal/hexui":    true,
		"revtrail/internal/mdview":   true,
		"revtrail/internal/mergeui":  true,
		"revtrail/internal/pdfui":    true,
		"revtrail/internal/syntax":   true,
		"revtrail/internal/theme":    true,
		"revtrail/internal/widget":   true,
	}
	for _, pkg := range internalPackages(t) {
		if uiPackages[pkg] || pkg == "revtrail/internal/arch" {
			continue
		}
		dir := filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(pkg, "revtrail/")))
		info, err := build.ImportDir(dir, 0)
		if err != nil {
			t.Fatalf("%s: %v", pkg, err)
		}
		for _, imp := range info.Imports {
			if imp == "github.com/egoist/mygo/ui" || strings.HasPrefix(imp, "github.com/egoist/mygo/ui/") {
				t.Errorf("%s imports %s: pure domain packages must not depend on mygo/ui", pkg, imp)
			}
		}
	}
}

// TestOnlyPlatformImportsObjC keeps direct purego/objc AppKit FFI confined to
// internal/platform across all build-tagged source files.
func TestOnlyPlatformImportsObjC(t *testing.T) {
	fset := token.NewFileSet()
	for _, pkg := range internalPackages(t) {
		if pkg == "revtrail/internal/platform" {
			continue
		}
		dir := strings.TrimPrefix(pkg, "revtrail/")
		for _, name := range goFilesOrNone(filepath.Join(root, dir)) {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(root, dir, name), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("%s/%s: %v", dir, name, err)
			}
			for _, imp := range f.Imports {
				path, _ := strconv.Unquote(imp.Path.Value)
				if path == "github.com/ebitengine/purego/objc" || strings.HasPrefix(path, "github.com/ebitengine/purego/objc/") {
					t.Errorf("%s/%s imports %s: move native AppKit/ObjC calls into internal/platform", dir, name, path)
				}
			}
		}
	}
}

// TestAppDoesNotRunRawGitCommands keeps git CLI subcommands and flags
// encapsulated inside internal/git instead of leaking into internal/app.
func TestAppDoesNotRunRawGitCommands(t *testing.T) {
	fset := token.NewFileSet()
	appDir := filepath.Join(root, "internal", "app")
	for _, name := range goFiles(t, filepath.Join("internal", "app")) {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(appDir, name), nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if ok && pkg.Name == "git" && (sel.Sel.Name == "Command" || sel.Sel.Name == "Network") {
				t.Errorf("%s calls git.%s: move the git operation into internal/git", fset.Position(sel.Pos()), sel.Sel.Name)
			}
			return true
		})
	}
}

// TestGitStartsProcessesInOnePlace keeps every git process of internal/git
// on the one environment git.go sets up: no locks, prompts or pagers, and
// English messages, which the package matches to classify failures.
func TestGitStartsProcessesInOnePlace(t *testing.T) {
	fset := token.NewFileSet()
	dir := filepath.Join(root, "internal", "git")
	for _, name := range goFiles(t, filepath.Join("internal", "git")) {
		if name == "git.go" || strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if sel, ok := n.(*ast.SelectorExpr); ok {
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "exec" && strings.HasPrefix(sel.Sel.Name, "Command") {
					t.Errorf("%s calls exec.%s: start git through command in git.go", fset.Position(sel.Pos()), sel.Sel.Name)
				}
			}
			return true
		})
	}
}

// docDirs are the directories that hold a package and so an L2 doc.go:
// the packages under internal/, locales and the tools under scripts.
// Colors are defined in internal/theme only, so both appearances stay in
// one place: everything else takes them from theme.Of(c) or theme's names.
func TestColorsLiveInTheme(t *testing.T) {
	fset := token.NewFileSet()
	for _, pkg := range internalPackages(t) {
		dir := strings.TrimPrefix(pkg, "revtrail/")
		if dir == "internal/theme" {
			continue
		}
		for _, name := range goFilesOrNone(filepath.Join(root, dir)) {
			if strings.HasSuffix(name, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(fset, filepath.Join(root, dir, name), nil, 0)
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				var sel *ast.SelectorExpr
				switch n := n.(type) {
				case *ast.CallExpr:
					sel, _ = n.Fun.(*ast.SelectorExpr)
				case *ast.CompositeLit:
					sel, _ = n.Type.(*ast.SelectorExpr)
				}
				if sel == nil {
					return true
				}
				if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "ui" && slices.Contains([]string{"RGB", "RGBA", "Hex", "Color"}, sel.Sel.Name) {
					t.Errorf("%s writes a color (ui.%s): define it in internal/theme", fset.Position(sel.Pos()), sel.Sel.Name)
				}
				return true
			})
		}
	}
}

func docDirs(t *testing.T) []string {
	t.Helper()
	var dirs []string
	for _, top := range []string{"internal", "locales", "scripts"} {
		err := filepath.WalkDir(filepath.Join(root, top), func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && len(goFilesOrNone(path)) > 0 {
				rel, _ := filepath.Rel(root, path)
				dirs = append(dirs, filepath.ToSlash(rel))
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	slices.Sort(dirs)
	return dirs
}

// TestEveryPackageHasL2 holds the L2 of AGENTS.md's document protocol: a
// doc.go per package carrying the package comment, its parent, a line for
// each source file and the [PROTOCOL] line; no other file has a package
// comment.
func TestEveryPackageHasL2(t *testing.T) {
	for _, dir := range docDirs(t) {
		data, err := os.ReadFile(filepath.Join(root, dir, "doc.go"))
		if err != nil {
			t.Errorf("%s has no doc.go: write its L2 (see AGENTS.md)", dir)
			continue
		}
		doc := string(data)
		for _, want := range []string{"L2 | 父级:", "[PROTOCOL]:"} {
			if !strings.Contains(doc, want) {
				t.Errorf("%s/doc.go lacks %q", dir, want)
			}
		}
		fset := token.NewFileSet()
		testCount := 0
		for _, name := range goFiles(t, dir) {
			if strings.HasSuffix(name, "_test.go") {
				testCount++
				continue
			}
			if name == "doc.go" {
				continue
			}
			if !strings.Contains(doc, "- "+name+"：") {
				t.Errorf("%s/doc.go does not list %s", dir, name)
			}
			f, err := parser.ParseFile(fset, filepath.Join(root, dir, name), nil, parser.ParseComments|parser.PackageClauseOnly)
			if err != nil {
				t.Fatal(err)
			}
			if f.Doc != nil {
				t.Errorf("%s/%s has a package comment: it belongs in doc.go, leave a blank line after the L3 header", dir, name)
			}
		}
		testCountRe := regexp.MustCompile(`（(\d+)\s*个文件）`)
		for _, line := range strings.Split(doc, "\n") {
			if _, item, ok := strings.Cut(line, "//   - "); ok {
				name, desc, _ := strings.Cut(item, "：")
				if name == "*_test.go" {
					if m := testCountRe.FindStringSubmatch(desc); len(m) == 2 {
						wantCount, _ := strconv.Atoi(m[1])
						if wantCount != testCount {
							t.Errorf("%s/doc.go reports %d *_test.go files, actual is %d", dir, wantCount, testCount)
						}
					}
				}
				if strings.HasSuffix(name, ".go") && !strings.Contains(name, "*") {
					if _, err := os.Stat(filepath.Join(root, dir, name)); err != nil {
						t.Errorf("%s/doc.go lists %s, which does not exist", dir, name)
					}
				}
			}
		}
	}
}

// TestEverySourceFileHasL3 holds the L3 of the protocol: each source file
// but doc.go, tests and generated files opens with its INPUT, OUTPUT, POS
// and PROTOCOL lines, after a build constraint if it has one.
func TestEverySourceFileHasL3(t *testing.T) {
	for _, dir := range docDirs(t) {
		for _, name := range goFiles(t, dir) {
			if name == "doc.go" || strings.HasSuffix(name, "_test.go") {
				continue
			}
			data, err := os.ReadFile(filepath.Join(root, dir, name))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(string(data), "\n")
			if strings.HasPrefix(lines[0], "// Code generated") {
				continue
			}
			if strings.HasPrefix(lines[0], "//go:build") {
				lines = lines[2:]
			}
			for i, want := range []string{"// INPUT: ", "// OUTPUT: ", "// POS: ", "// PROTOCOL: "} {
				if i >= len(lines) || !strings.HasPrefix(lines[i], want) {
					t.Errorf("%s/%s: line %d should start %q: write its L3 header (see AGENTS.md)", dir, name, i+1, want)
					break
				}
			}
		}
	}
}

// internalPackages lists the packages under internal/, as import paths.
func internalPackages(t *testing.T) []string {
	t.Helper()
	var pkgs []string
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if len(goFilesOrNone(path)) == 0 {
			return nil
		}
		pkgs = append(pkgs, "revtrail/"+filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(pkgs)
	return pkgs
}

func goFilesOrNone(dir string) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			names = append(names, e.Name())
		}
	}
	return names
}
