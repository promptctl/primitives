package moduletest

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// cacheTopLevelDecls is the complete list of exported package-level
// functions and values each cache package may declare. Both cache packages
// get the same list because their surfaces are identical by ruling.
//
// The constructors that are absent matter more than the ones present: there is
// no New2QWithEvict and no NewTwoQueueWithEvict on either version, because
// TwoQueueCache notifies nobody when an entry leaves. Adding one is a kindness
// an implementer offers unprompted, and it is observable, so this list is what
// stops it.
var cacheTopLevelDecls = []string{
	"Default2QGhostEntries",
	"Default2QRecentRatio",
	"DefaultEvictedBufferSize",
	"New",
	"New2Q",
	"New2QParams",
	"NewWithEvict",
}

// exportedDeclsByPackage is the module's entire importable surface: every
// top-level package, mapped to the complete list of exported package-level
// functions and values it may declare. Everything else this module contains
// must be unexported or fenced under internal/. The two cache packages are
// the import paths .5 rewrote the consuming build onto; filelock joined
// under links-licensing-c0ce.4. [LAW:one-source-of-truth] Both surface tests
// below derive from this one map.
var exportedDeclsByPackage = map[string][]string{
	"github.com/promptctl/primitives/lru":    cacheTopLevelDecls,
	"github.com/promptctl/primitives/lruany": cacheTopLevelDecls,
	"github.com/promptctl/primitives/filelock": {
		"Acquire",
		"ErrLocked",
		"ErrTimeout",
		"New",
		"SleepWithContext",
	},
}

// topLevelPackages is derived from exportedDeclsByPackage; the map's key set
// is the one authority on what this module lets importers see.
func topLevelPackagesSorted() []string {
	var pkgs []string
	for pkg := range exportedDeclsByPackage {
		pkgs = append(pkgs, pkg)
	}
	sort.Strings(pkgs)
	return pkgs
}

// moduleRoot returns the directory holding go.mod. It starts from this file's
// own compiled-in path rather than the working directory, so the tests keep
// working wherever they are invoked from, and it walks up looking for go.mod
// rather than counting directory levels: the level count is a fact the
// filesystem already holds, and a copy of it in this function would go stale
// the first time this test package moves.
//
// [LAW:one-source-of-truth]
func moduleRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller could not report this test file's path")
	}
	for dir := filepath.Dir(thisFile); ; {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatalf("no go.mod in any parent of %s", thisFile)
		}
		dir = parent
	}
}

// TestS3OnlyEnumeratedImportablePackages asserts that the module offers
// exactly the enumerated top-level packages to importers. `go list` is the
// authority here rather than a directory walk, because a directory walk would
// be a second, weaker model of what the go command considers a package.
func TestS3OnlyEnumeratedImportablePackages(t *testing.T) {
	root := moduleRoot(t)
	cmd := exec.Command("go", "list", "./...")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list ./... in %s: %v", root, err)
	}

	var importable []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		pkg := strings.TrimSpace(line)
		if pkg == "" {
			continue
		}
		// An internal/ package cannot be imported from outside this module, so
		// it is not surface. Everything else is.
		if strings.Contains(pkg, "/internal/") || strings.HasSuffix(pkg, "/internal") {
			continue
		}
		importable = append(importable, pkg)
	}
	sort.Strings(importable)

	want := topLevelPackagesSorted()
	if strings.Join(importable, ",") != strings.Join(want, ",") {
		t.Errorf("importable packages\n got: %v\nwant: %v", importable, want)
	}
}

// TestS6NoUnenumeratedExportedDeclarations parses this module's own source and
// compares every exported package-level function and value against the literal
// list above.
//
// Reflection cannot do this job: it enumerates a type's methods but has no
// access to a package's top-level declarations, and a test cannot name an
// identifier that does not exist without failing to compile — so the check
// that catches an *extra* declaration has to read the source.
func TestS6NoUnenumeratedExportedDeclarations(t *testing.T) {
	root := moduleRoot(t)
	for _, pkg := range topLevelPackagesSorted() {
		dir := filepath.Join(root, filepath.Base(pkg))
		got := exportedDeclsIn(t, dir)

		want := append([]string(nil), exportedDeclsByPackage[pkg]...)
		sort.Strings(want)

		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("%s exported package-level declarations\n got: %v\nwant: %v",
				pkg, got, want)
		}
	}
}

// exportedDeclsIn returns the sorted names of every exported package-level
// function and value declared in dir's non-test Go files. Type declarations
// are out of scope: the surface test covers the types through their method
// sets.
func exportedDeclsIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}

	fset := token.NewFileSet()
	var names []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatalf("parsing %s: %v", name, err)
		}
		for _, decl := range file.Decls {
			names = append(names, exportedNamesOf(decl)...)
		}
	}
	sort.Strings(names)
	return names
}

// exportedNamesOf returns the exported package-level names a single
// declaration introduces. A method (a FuncDecl with a receiver) introduces
// none: it belongs to its type's method set, which the reflection tests own.
func exportedNamesOf(decl ast.Decl) []string {
	var names []string
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if d.Recv == nil && d.Name.IsExported() {
			names = append(names, d.Name.Name)
		}
	case *ast.GenDecl:
		for _, spec := range d.Specs {
			value, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			for _, ident := range value.Names {
				if ident.IsExported() {
					names = append(names, ident.Name)
				}
			}
		}
	}
	return names
}
