// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package spring

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/build"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
)

// TestOnePropertyReader fails when code in internal/spring or cmd/jago
// can read packaged configuration anywhere but reference.go. A Spring
// property decided from the packaged files alone, or from part of the
// sources, credits what outside configuration can replace; it failed
// review in T32, T35, T34 and T33 before this rule. Every property read
// goes through Index.Property, PropertyList, EntryKeys or
// ResolvePlaceholders, which decide only against a reference
// configuration that rt/config.Load resolved.
//
// What this proves and what it only trips on. Go cannot hide a field of
// appjar.App from one package and show it to another, and the archive's
// resources feed the build, the census and the sweep as well, so the
// rule is a tripwire, checked on the type-checked package rather than on
// its spelling:
//
//   - The archive's resource fields (Resources, LibMeta, LibResources,
//     DuplicateConfiguration) are used only in reference.go and
//     resources.go, except to index one by a constant name that is not a
//     configuration file. A concatenated or formatted name is evaluated,
//     a computed one is refused, and so is ranging over them. The
//     readers in resources.go never hand out a Boot configuration file.
//   - Only the appjar functions and methods listed in appjarAPI are
//     called. A new helper on the archive is refused until it is read
//     and listed.
//   - The archive, or a resource map or file, is handed only to the
//     functions of other packages listed in archiveHandoffs. A helper
//     elsewhere that could read configuration is refused until listed.
//   - No file imports rt/config or a YAML parser, calls
//     appjar.IsBootConfiguration, or names a .properties, .yml or .yaml
//     file in a string literal.
//
// A line that does one of these for another reason (a message, a
// non-Spring resource) says so with "config:ok" on it.
func TestOnePropertyReader(t *testing.T) {
	var bad []string
	for _, pkg := range []string{".", "../../cmd/jago"} {
		bad = append(bad, propertyReads(t, pkg, "")...)
	}
	if len(bad) != 0 {
		t.Fatalf("packaged configuration can be read outside reference.go; decide properties through Index.Property, PropertyList, EntryKeys or ResolvePlaceholders:\n%s", strings.Join(bad, "\n"))
	}
}

// TestOnePropertyReaderCatchesADirectRead seeds the reads the rule
// exists for, each in a copy of package spring, and checks that every
// one is reported.
func TestOnePropertyReaderCatchesADirectRead(t *testing.T) {
	for name, tc := range map[string]struct{ body, want string }{
		"T34's parser": {`package spring

import (
	"gopkg.in/yaml.v3"

	"github.com/marcelocantos/jago/internal/appjar"
)

func seededRead(ix *Index) {
	for name, data := range ix.App.Resources {
		if appjar.IsBootConfiguration(name) || name == "application.yml" {
			var v any
			_ = yaml.Unmarshal(data, &v)
		}
	}
}
`, "imports gopkg.in/yaml.v3"},
		"concatenated name": {`package spring

func seededRead(ix *Index) []byte { return ix.App.Resources["application."+"yml"] }
`, `indexes appjar.App.Resources by "application.yml"`},
		"computed name": {`package spring

import "fmt"

func seededRead(ix *Index) []byte { return ix.App.Resources[fmt.Sprintf("application.%s", "yml")] }
`, "indexes appjar.App.Resources by a computed name"},
		"range": {`package spring

import "strings"

func seededRead(ix *Index) bool {
	for _, data := range ix.App.Resources {
		if strings.Contains(string(data), "spring.temporal.workers") {
			return true
		}
	}
	return false
}
`, "uses appjar.App.Resources"},
		"library copies": {`package spring

func seededRead(ix *Index) int { return len(ix.App.LibMeta) }
`, "uses appjar.App.LibMeta"},
		"unlisted archive helper": {`package spring

import _ "github.com/marcelocantos/jago/internal/appjar"

func seededRead(ix *Index) int { return len(ix.App.AllBodies("application.yml")) }
`, "calls appjar."},
		"helper in another package": {`package spring

import "github.com/marcelocantos/jago/internal/sweep"

func seededRead(ix *Index) { _ = sweep.Run(ix.App, nil, nil) }
`, "hands the archive to"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "seeded.go"), []byte(tc.body), 0o644); err != nil {
				t.Fatal(err)
			}
			got := strings.Join(directPropertyReads(t, dir), "\n")
			if !strings.Contains(got, tc.want) {
				t.Fatalf("seeded read not reported as %q; the rule reported:\n%s", tc.want, got)
			}
		})
	}
}

// directPropertyReads checks package spring with the Go files in dir
// added to it, replacing any of the same name, and returns what the rule
// reports for those files. A seeded file that does not type-check is
// reported too: a read through a helper that does not exist is a read
// through one that would have to be added.
func directPropertyReads(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	abs, _ := filepath.Abs(dir)
	for _, b := range propertyReads(t, ".", dir) {
		if strings.HasPrefix(b, abs) || strings.HasPrefix(b, dir) {
			out = append(out, b)
		}
	}
	return out
}

// appjarAPI are the appjar functions and methods internal/spring and
// cmd/jago may call outside the reader: none returns a Boot
// configuration file's contents.
var appjarAPI = map[string]bool{
	"Load": true, "LoadArchive": true, // build the archive
	"MainAttributes": true, "ManifestAttribute": true, // the manifest
	"App.AppClasses": true, "App.ClassIssue": true, "App.OrdinaryClass": true, // classes
	"App.ClassConflict": true, "App.Alternates": true, "App.AdoptClasses": true,
}

// archiveHandoffs are the functions of other packages that internal/spring
// and cmd/jago may hand the archive or its resources to. Each was read:
// it decides no Spring property from packaged configuration.
var archiveHandoffs = map[string]bool{
	// The closure and the model read class files only.
	"github.com/marcelocantos/jago/internal/closure.New":         true,
	"github.com/marcelocantos/jago/internal/closure.NewWithScan": true,
	"github.com/marcelocantos/jago/internal/closure.Covers":      true,
	"github.com/marcelocantos/jago/internal/model.Build":         true,
	// The sweep reads every resource for class names, which only adds
	// classes to what is examined; it decides no property.
	"github.com/marcelocantos/jago/internal/sweep.Covers":       true,
	"github.com/marcelocantos/jago/internal/sweep.RunWithFacts": true,
	// jago census and jago wiringcheck, not jago try: the census names
	// the environments a service's files declare, and the wiring check
	// compares the build's own candidates.
	"github.com/marcelocantos/jago/internal/census.Measure":          true,
	"github.com/marcelocantos/jago/internal/build.CompareCandidates": true,
}

var (
	exportOnce sync.Once
	exportData map[string]string
	exportErr  error
)

// exportImporter type-checks against the compiled export data of the
// two packages' dependencies, which go list builds through the cache.
func exportImporter(t *testing.T, fset *token.FileSet) types.Importer {
	t.Helper()
	exportOnce.Do(func() {
		cmd := exec.Command("go", "list", "-export", "-deps", "-f", "{{.ImportPath}}\t{{.Export}}", ".", "../../cmd/jago")
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			exportErr = err
			return
		}
		exportData = map[string]string{}
		sc := bufio.NewScanner(bytes.NewReader(out))
		for sc.Scan() {
			if path, file, ok := strings.Cut(sc.Text(), "\t"); ok && file != "" {
				exportData[path] = file
			}
		}
	})
	if exportErr != nil {
		t.Fatalf("go list -export: %v", exportErr)
	}
	return importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		file, ok := exportData[path]
		if !ok {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(file)
	})
}

// propertyReads type-checks the package in pkgDir, with the Go files in
// overlay (if any) added, and applies the rule.
func propertyReads(t *testing.T, pkgDir, overlay string) []string {
	t.Helper()
	bp, err := build.ImportDir(pkgDir, 0)
	if err != nil {
		t.Fatal(err)
	}
	paths := map[string]string{}
	for _, name := range bp.GoFiles {
		paths[name] = filepath.Join(pkgDir, name)
	}
	if overlay != "" {
		entries, err := os.ReadDir(overlay)
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if strings.HasSuffix(e.Name(), ".go") {
				paths[e.Name()] = filepath.Join(overlay, e.Name())
			}
		}
	}
	fset := token.NewFileSet()
	var files []*ast.File
	lines := map[string][]string{}
	names := make([]string, 0, len(paths))
	for name := range paths {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		data, err := os.ReadFile(paths[name])
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, paths[name], data, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
		lines[paths[name]] = strings.Split(string(data), "\n")
	}
	var bad []string
	info := &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	conf := types.Config{Importer: exportImporter(t, fset), Error: func(err error) {
		bad = append(bad, err.Error()+" (does not type-check)")
	}}
	_, _ = conf.Check(bp.ImportPath, fset, files, info)
	if overlay == "" && len(bad) != 0 {
		t.Fatalf("%s does not type-check: %s", pkgDir, strings.Join(bad, "\n"))
	}
	const appjarPath = "github.com/marcelocantos/jago/internal/appjar"
	isConfigName := func(s string) bool {
		return appjar.IsBootConfiguration(s) || strings.HasSuffix(s, ".properties") ||
			strings.HasSuffix(s, ".yml") || strings.HasSuffix(s, ".yaml")
	}
	archiveType := func(tp types.Type) bool {
		s := types.TypeString(tp, nil)
		return strings.Contains(s, appjarPath+".App") || strings.Contains(s, appjarPath+".LibFile") || s == "map[string][]byte"
	}
	for _, f := range files {
		file := fset.Position(f.Pos()).Filename
		reader := filepath.Clean(filepath.Dir(file)) == filepath.Clean(pkgDir) &&
			bp.Name == "spring" && (filepath.Base(file) == "reference.go" || filepath.Base(file) == "resources.go")
		report := func(pos token.Pos, what string) {
			p := fset.Position(pos)
			if strings.Contains(lines[p.Filename][p.Line-1], "config:ok") {
				return
			}
			bad = append(bad, p.String()+": "+what)
		}
		if reader {
			continue
		}
		for _, imp := range f.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if path == "github.com/marcelocantos/jago/rt/config" || strings.Contains(path, "yaml") {
				report(imp.Pos(), "imports "+path)
			}
		}
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			parent := ast.Node(nil)
			if len(stack) != 0 {
				parent = stack[len(stack)-1]
			}
			stack = append(stack, n)
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if sel := info.Selections[x]; sel != nil && sel.Kind() == types.FieldVal {
					field := sel.Obj()
					recv := types.TypeString(sel.Recv(), nil)
					if field.Pkg() != nil && field.Pkg().Path() == appjarPath && strings.HasSuffix(recv, appjarPath+".App") {
						switch field.Name() {
						case "Resources", "LibMeta", "LibResources", "DuplicateConfiguration":
							what := "uses appjar.App." + field.Name()
							if ix, ok := parent.(*ast.IndexExpr); ok && ix.X == x {
								if tv := info.Types[ix.Index]; tv.Value != nil && tv.Value.Kind() == constant.String {
									key := constant.StringVal(tv.Value)
									if !isConfigName(key) {
										break
									}
									what = "indexes appjar.App." + field.Name() + " by " + strconv.Quote(key)
								} else {
									what = "indexes appjar.App." + field.Name() + " by a computed name"
								}
							}
							report(x.Pos(), what+": read resources through resources.go or reference.go")
						}
					}
				}
				if obj := info.Uses[x.Sel]; obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == appjarPath {
					if fn, ok := obj.(*types.Func); ok {
						name := fn.Name()
						if recv := fn.Type().(*types.Signature).Recv(); recv != nil {
							name = strings.TrimPrefix(types.TypeString(recv.Type(), func(*types.Package) string { return "" }), "*") + "." + name
						}
						if !appjarAPI[name] {
							report(x.Pos(), "calls appjar."+name+", which is not in appjarAPI: read it, then list it")
						}
					}
				}
			case *ast.CallExpr:
				var callee types.Object
				switch fn := x.Fun.(type) {
				case *ast.SelectorExpr:
					callee = info.Uses[fn.Sel]
				case *ast.Ident:
					callee = info.Uses[fn]
				}
				fn, ok := callee.(*types.Func)
				if !ok || fn.Pkg() == nil || !strings.HasPrefix(fn.Pkg().Path(), "github.com/marcelocantos/jago/") ||
					fn.Pkg().Path() == appjarPath || fn.Pkg().Path() == bp.ImportPath ||
					fn.Pkg().Path() == "github.com/marcelocantos/jago/internal/spring" {
					break
				}
				for _, arg := range x.Args {
					if tv, ok := info.Types[arg]; ok && archiveType(tv.Type) {
						name := fn.Pkg().Path() + "." + fn.Name()
						if !archiveHandoffs[name] {
							report(x.Pos(), "hands the archive to "+name+", which is not in archiveHandoffs: read it, then list it")
						}
						break
					}
				}
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					break
				}
				if s, err := strconv.Unquote(x.Value); err == nil && isConfigName(s) {
					report(x.Pos(), "names "+strconv.Quote(s))
				}
			}
			return true
		})
	}
	return bad
}
