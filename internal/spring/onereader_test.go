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
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/child"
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
//     The field is matched as appjar's own, so reaching it through a
//     struct that embeds the archive is the same use.
//   - A value that holds the archive, a resource map or a resource file
//     (directly or through pointers, fields, elements or embedding) is
//     handed only to this package, internal/spring, appjar, or a
//     function listed in archiveHandoffs, in any module: a helper that
//     could read configuration, an encoder that copies it out
//     (json.Marshal takes any) or a function value is refused until
//     listed. Converting such a value to an interface (a conversion, an
//     assignment, a return, a composite literal or a send) is refused
//     too, since an interface value can be handed anywhere.
//   - No file imports rt/config or a YAML parser, calls
//     appjar.IsBootConfiguration, or names a .properties, .yml or .yaml
//     file in a string literal.
//
// reference.go and resources.go are the readers and are not checked by
// this rule: TestResourceReadersRefuseBootConfiguration tests that no
// reader in resources.go hands out a Boot configuration file, and
// reference.go reads configuration only through rt/config.Load.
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
		"promoted field": {`package spring

import "github.com/marcelocantos/jago/internal/appjar"

type box struct{ *appjar.App }

func seededRead(ix *Index, name string) []byte { b := box{ix.App}; return b.Resources[name] }
`, "indexes appjar.App.Resources by a computed name"},
		"encoder outside the module": {`package spring

import "encoding/json"

func seededRead(ix *Index) ([]byte, error) { return json.Marshal(ix.App) }
`, "hands the archive to encoding/json.Marshal"},
		"encoder through a holder": {`package spring

import "encoding/json"

type holder struct{ ix *Index }

func seededRead(ix *Index) ([]byte, error) { return json.Marshal(holder{ix}) }
`, "hands the archive to encoding/json.Marshal"},
		"interface by assignment": {`package spring

func seededRead(ix *Index) any { var v any; v = ix.App; return v }
`, "stores the archive in an interface"},
		"interface by return": {`package spring

func seededRead(ix *Index) any { return ix.App.LibMeta }
`, "returns the archive as an interface"},
		"function value": {`package spring

import "encoding/json"

func seededRead(ix *Index) ([]byte, error) { f := json.Marshal; return f(ix) }
`, "hands the archive to a function value"},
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
	"github.com/marcelocantos/jago/internal/closure.New":                true,
	"github.com/marcelocantos/jago/internal/closure.NewWithScan":        true,
	"github.com/marcelocantos/jago/internal/closure.Attestation.Covers": true,
	"github.com/marcelocantos/jago/internal/model.Build":                true,
	// The sweep reads every resource for class names, which only adds
	// classes to what is examined; it decides no property.
	"github.com/marcelocantos/jago/internal/sweep.BodyAttestation.Covers": true,
	"github.com/marcelocantos/jago/internal/sweep.RunWithFacts":           true,
	// jago census and jago wiringcheck, not jago try: the census names
	// the environments a service's files declare, and the wiring check
	// compares the build's own candidates.
	"github.com/marcelocantos/jago/internal/census.Measure":          true,
	"github.com/marcelocantos/jago/internal/build.CompareCandidates": true,
	// jago wiringcheck and jago wiringplan generate and run a build: the
	// resources are embedded for the generated program, whose own
	// rt/config decides its properties at run time.
	"github.com/marcelocantos/jago/internal/build.CheckWiring": true,
	"github.com/marcelocantos/jago/internal/gen.PlanWiring":    true,
	// The JPA witness load (jago closure and jago try -jpa-witness,
	// jago jpa) reads class files (app.Classes), jar names (app.Jars) and
	// spring.Index.Operations, and hashes the jar file; through
	// jpawrite.Resolve likewise. It decides no property.
	"github.com/marcelocantos/jago/internal/jparead.Load": true,
	// Generic container helpers copy what they are given and read no
	// resource themselves.
	"slices.Collect": true, "slices.Sorted": true, "maps.Keys": true,
	"sort.Slice": true, "sort.SliceStable": true,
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
		cmd := child.Command("go", "list", "-export", "-deps", "-f", "{{.ImportPath}}\t{{.Export}}", ".", "../../cmd/jago")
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
		Defs:       map[*ast.Ident]types.Object{},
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
	// holdsArchive reports whether a value of type tp can reach the
	// archive, a resource map or a resource file.
	seen := map[types.Type]bool{}
	var holdsArchive func(tp types.Type) bool
	holdsArchive = func(tp types.Type) bool {
		if v, ok := seen[tp]; ok {
			return v
		}
		seen[tp] = false
		var r bool
		switch x := tp.(type) {
		case *types.Named:
			if o := x.Obj(); o.Pkg() != nil && o.Pkg().Path() == appjarPath && (o.Name() == "App" || o.Name() == "LibFile") {
				r = true
			} else {
				r = holdsArchive(x.Underlying())
			}
		case *types.Alias:
			r = holdsArchive(types.Unalias(x))
		case *types.Pointer:
			r = holdsArchive(x.Elem())
		case *types.Slice:
			r = holdsArchive(x.Elem())
		case *types.Array:
			r = holdsArchive(x.Elem())
		case *types.Chan:
			r = holdsArchive(x.Elem())
		case *types.Map:
			r = holdsArchive(x.Key()) || holdsArchive(x.Elem())
		case *types.Struct:
			// Only exported fields: code outside the declaring package
			// reaches an unexported one only through that package's own
			// functions, which are handoffs of their own.
			for i := 0; i < x.NumFields() && !r; i++ {
				if f := x.Field(i); f.Exported() || f.Pkg() == nil || f.Pkg().Path() == bp.ImportPath {
					r = holdsArchive(f.Type())
				}
			}
		}
		seen[tp] = r
		return r
	}
	// A resource map handed on by itself is the archive's too; one held
	// in another structure is that structure's own data.
	resourceMap := types.NewMap(types.Typ[types.String], types.NewSlice(types.Typ[types.Byte]))
	holds := func(tp types.Type) bool {
		return tp != nil && (types.Identical(tp.Underlying(), resourceMap) || holdsArchive(tp))
	}
	isInterface := func(tp types.Type) bool { return tp != nil && types.IsInterface(tp) }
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
					if field.Pkg() != nil && field.Pkg().Path() == appjarPath {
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
				if tv, ok := info.Types[x.Fun]; ok && tv.IsType() {
					// A conversion: to an interface, the value can go anywhere.
					if len(x.Args) == 1 && isInterface(tv.Type) && holds(info.TypeOf(x.Args[0])) {
						report(x.Pos(), "converts the archive to "+types.TypeString(tv.Type, nil)+", which can be handed anywhere")
					}
					break
				}
				var callee types.Object
				switch fn := ast.Unparen(x.Fun).(type) {
				case *ast.SelectorExpr:
					callee = info.Uses[fn.Sel]
				case *ast.Ident:
					callee = info.Uses[fn]
				case *ast.IndexExpr: // an instantiated generic function
					if id, ok := fn.X.(*ast.SelectorExpr); ok {
						callee = info.Uses[id.Sel]
					} else if id, ok := fn.X.(*ast.Ident); ok {
						callee = info.Uses[id]
					}
				}
				if _, ok := callee.(*types.Builtin); ok {
					break
				}
				name := "a function value"
				if fn, ok := callee.(*types.Func); ok && fn.Pkg() != nil {
					if p := fn.Pkg().Path(); p == appjarPath || p == bp.ImportPath || p == "github.com/marcelocantos/jago/internal/spring" {
						break
					}
					name = fn.Pkg().Path() + "." + fn.Name()
					if recv := fn.Type().(*types.Signature).Recv(); recv != nil {
						name = fn.Pkg().Path() + "." + strings.TrimPrefix(types.TypeString(recv.Type(), func(*types.Package) string { return "" }), "*") + "." + fn.Name()
					}
				}
				for _, arg := range x.Args {
					if holds(info.TypeOf(arg)) {
						if !archiveHandoffs[name] {
							report(x.Pos(), "hands the archive to "+name+", which is not in archiveHandoffs: read it, then list it")
						}
						break
					}
				}
			case *ast.AssignStmt:
				if x.Tok == token.ASSIGN && len(x.Lhs) == len(x.Rhs) {
					for i, r := range x.Rhs {
						if isInterface(info.TypeOf(x.Lhs[i])) && holds(info.TypeOf(r)) {
							report(r.Pos(), "stores the archive in an interface, which can be handed anywhere")
						}
					}
				}
			case *ast.ValueSpec:
				if x.Type != nil && isInterface(info.TypeOf(x.Type)) {
					for _, v := range x.Values {
						if holds(info.TypeOf(v)) {
							report(v.Pos(), "stores the archive in an interface, which can be handed anywhere")
						}
					}
				}
			case *ast.SendStmt:
				if ch, ok := info.TypeOf(x.Chan).Underlying().(*types.Chan); ok && isInterface(ch.Elem()) && holds(info.TypeOf(x.Value)) {
					report(x.Value.Pos(), "sends the archive as an interface, which can be handed anywhere")
				}
			case *ast.CompositeLit:
				var elem func(i int, e ast.Expr) types.Type
				switch u := info.TypeOf(x).Underlying().(type) {
				case *types.Slice:
					elem = func(int, ast.Expr) types.Type { return u.Elem() }
				case *types.Array:
					elem = func(int, ast.Expr) types.Type { return u.Elem() }
				case *types.Map:
					elem = func(int, ast.Expr) types.Type { return u.Elem() }
				case *types.Struct:
					elem = func(i int, e ast.Expr) types.Type {
						if kv, ok := e.(*ast.KeyValueExpr); ok {
							if id, ok := kv.Key.(*ast.Ident); ok {
								if o := info.Uses[id]; o != nil {
									return o.Type()
								}
							}
							return nil
						}
						if i < u.NumFields() {
							return u.Field(i).Type()
						}
						return nil
					}
				}
				if elem != nil {
					for i, e := range x.Elts {
						v := e
						if kv, ok := e.(*ast.KeyValueExpr); ok {
							v = kv.Value
						}
						if isInterface(elem(i, e)) && holds(info.TypeOf(v)) {
							report(v.Pos(), "stores the archive in an interface, which can be handed anywhere")
						}
					}
				}
			case *ast.ReturnStmt:
				var sig *types.Signature
				for i := len(stack) - 2; i >= 0 && sig == nil; i-- {
					switch fn := stack[i].(type) {
					case *ast.FuncDecl:
						if o, ok := info.Defs[fn.Name].(*types.Func); ok {
							sig = o.Type().(*types.Signature)
						}
					case *ast.FuncLit:
						sig, _ = info.TypeOf(fn).(*types.Signature)
					}
				}
				if sig != nil && sig.Results().Len() == len(x.Results) {
					for i, r := range x.Results {
						if isInterface(sig.Results().At(i).Type()) && holds(info.TypeOf(r)) {
							report(r.Pos(), "returns the archive as an interface, which can be handed anywhere")
						}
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
