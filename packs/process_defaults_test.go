// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package packs

import (
	"bytes"
	"encoding/json"
	"fmt"
	"go/ast"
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
	"testing"
)

const module = "github.com/marcelocantos/jago"

// processDefault is the source mark (rt/java/process_default.go).
const processDefault = "rt/java.ProcessDefault"

// runtimeCode is the runtime type-checked from source.
type runtimeCode struct {
	fset  *token.FileSet
	pkgs  []*runtimePkg
	paths []string
}

type runtimePkg struct {
	path  string // module-relative ("rt/java")
	files []*ast.File
	info  *types.Info
}

// loadRuntime type-checks the packages the model's templates import,
// with every dependency from its export data.
func loadRuntime(t *testing.T, m *Model) *runtimeCode {
	t.Helper()
	var paths []string
	seen := map[string]bool{}
	for _, p := range m.Imports {
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	args := []string{"list", "-export", "-deps", "-json=ImportPath,Dir,GoFiles,Export"}
	for _, p := range paths {
		args = append(args, module+"/"+p)
	}
	cmd := exec.Command("go", args...)
	cmd.Dir = ".."
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, stderr.String())
	}
	type listed struct {
		ImportPath, Dir, Export string
		GoFiles                 []string
	}
	exports := map[string]string{}
	byPath := map[string]listed{}
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var l listed
		if err := dec.Decode(&l); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		exports[l.ImportPath] = l.Export
		byPath[l.ImportPath] = l
	}
	rc := &runtimeCode{fset: token.NewFileSet(), paths: paths}
	imp := importer.ForCompiler(rc.fset, "gc", func(path string) (io.ReadCloser, error) {
		f, ok := exports[path]
		if !ok || f == "" {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(f)
	})
	for _, p := range paths {
		l := byPath[module+"/"+p]
		rp := &runtimePkg{path: p, info: &types.Info{Uses: map[*ast.Ident]types.Object{}, Defs: map[*ast.Ident]types.Object{}}}
		for _, name := range l.GoFiles {
			f, err := parser.ParseFile(rc.fset, filepath.Join(l.Dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			rp.files = append(rp.files, f)
		}
		conf := types.Config{Importer: imp.(types.ImporterFrom), Error: func(error) {}}
		if _, err := conf.Check(module+"/"+p, rc.fset, rp.files, rp.info); err != nil {
			t.Fatalf("type-checking %s: %v", p, err)
		}
		rc.pkgs = append(rc.pkgs, rp)
	}
	return rc
}

// funcKey names a function as process_defaults.txt does, or "" for one
// outside the module or a method called through an interface (dynamic).
func funcKey(f *types.Func) string {
	f = f.Origin()
	if f.Pkg() == nil || !strings.HasPrefix(f.Pkg().Path(), module+"/") {
		return ""
	}
	path := strings.TrimPrefix(f.Pkg().Path(), module+"/")
	sig := f.Type().(*types.Signature)
	if r := sig.Recv(); r != nil {
		if types.IsInterface(r.Type()) {
			return ""
		}
		rt := r.Type()
		if p, ok := rt.(*types.Pointer); ok {
			rt = p.Elem()
		}
		n, ok := rt.(*types.Named)
		if !ok {
			return ""
		}
		return path + "." + n.Obj().Name() + "." + f.Name()
	}
	return path + "." + f.Name()
}

// readers derives, for every function, what process defaults it reads:
// the literal it passes to ProcessDefault, and what every function it
// calls or refers to statically reads.
func (rc *runtimeCode) readers() map[string]map[string]bool {
	calls := map[string]map[string]bool{}
	reads := map[string]map[string]bool{}
	add := func(m map[string]map[string]bool, k, v string) {
		if m[k] == nil {
			m[k] = map[string]bool{}
		}
		m[k][v] = true
	}
	for _, p := range rc.pkgs {
		for _, f := range p.files {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				fn, _ := p.info.Defs[fd.Name].(*types.Func)
				if fn == nil {
					continue
				}
				key := funcKey(fn)
				if key == "" || key == processDefault {
					continue
				}
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					switch n := n.(type) {
					case *ast.CallExpr:
						if callee := calleeKey(p.info, n.Fun); callee == processDefault {
							what := "a process default"
							if len(n.Args) == 1 {
								if lit, ok := n.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
									what, _ = strconv.Unquote(lit.Value)
								}
							}
							add(reads, key, what)
						}
					case *ast.Ident:
						if obj, ok := p.info.Uses[n].(*types.Func); ok {
							if c := funcKey(obj); c != "" && c != processDefault {
								add(calls, key, c)
							}
						}
					}
					return true
				})
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for k, cs := range calls {
			for c := range cs {
				for what := range reads[c] {
					if !reads[k][what] {
						add(reads, k, what)
						changed = true
					}
				}
			}
		}
	}
	return reads
}

func calleeKey(info *types.Info, fun ast.Expr) string {
	var id *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	default:
		return ""
	}
	if obj, ok := info.Uses[id].(*types.Func); ok {
		return funcKey(obj)
	}
	return ""
}

func exportedKey(k string) bool {
	path, rest, _ := strings.Cut(k, ".")
	_ = path
	for _, part := range strings.Split(rest, ".") {
		if !token.IsExported(part) {
			return false
		}
	}
	return true
}

// TestProcessDefaultsAreCurrent: process_defaults.txt is what the
// runtime's source says, so the workflow marks derived from it cover
// every member whose Go reads a process default.
func TestProcessDefaultsAreCurrent(t *testing.T) {
	m, err := LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	reads := loadRuntime(t, m).readers()
	var keys []string
	for k := range reads {
		if exportedKey(k) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString("# Generated by TestProcessDefaultsAreCurrent (JAGO_UPDATE=1); see process_defaults.go.\n")
	for _, k := range keys {
		var what []string
		for w := range reads[k] {
			what = append(what, w)
		}
		sort.Strings(what)
		fmt.Fprintf(&b, "%s\t%s\n", k, strings.Join(what, ", "))
	}
	have, err := os.ReadFile("process_defaults.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(have) == b.String() {
		return
	}
	if os.Getenv("JAGO_UPDATE") != "" {
		if err := os.WriteFile("process_defaults.txt", []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Fatalf("packs/process_defaults.txt is not what the runtime's source says; rerun with JAGO_UPDATE=1 and review the difference")
}

// The runtime's direct reads of its host, and the functions allowed to
// make them without calling ProcessDefault, each with why.
var (
	hostReads = map[string]bool{
		"os.Getenv": true, "os.LookupEnv": true, "os.Environ": true, "time.Local": true,
		// The values initialised from the host, read through their
		// source functions.
		"rt/java.defaultZone": true, "rt/java.defaultLang": true, "rt/java.defaultCountry": true,
		"rt/jdbc.DefaultZone": true,
	}
	hostReaders = map[string]string{
		"rt/java.defaultZoneFromEnv": "initialises defaultZone, which DefaultZone reads",
		"rt/java.CoverMethod":        "test instrumentation (JAGO_COVER_OUT), not program behaviour",
		"rt/java.mutating":           "test instrumentation (JAGO_MUTATE), not program behaviour",
	}
)

// TestProcessDefaultsHaveOneSource: a function in the runtime that
// reads its host (the environment, the local zone, a value initialised
// from them) calls ProcessDefault, so it is marked; the few that do not
// are listed with why.
func TestProcessDefaultsHaveOneSource(t *testing.T) {
	m, err := LoadModel()
	if err != nil {
		t.Fatal(err)
	}
	rc := loadRuntime(t, m)
	used := map[string]bool{}
	for _, p := range rc.pkgs {
		for _, f := range p.files {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok || fd.Body == nil {
					continue
				}
				fn, _ := p.info.Defs[fd.Name].(*types.Func)
				if fn == nil {
					continue
				}
				key := funcKey(fn)
				var host []string
				marks := false
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					if call, ok := n.(*ast.CallExpr); ok && calleeKey(p.info, call.Fun) == processDefault {
						marks = true
					}
					id, ok := n.(*ast.Ident)
					if !ok {
						return true
					}
					obj := p.info.Uses[id]
					if obj == nil || obj.Pkg() == nil {
						return true
					}
					name := strings.TrimPrefix(obj.Pkg().Path(), module+"/") + "." + obj.Name()
					if _, isVar := obj.(*types.Var); isVar && obj.Parent() != obj.Pkg().Scope() {
						return true // a local or a field, not a package variable
					}
					if hostReads[name] {
						host = append(host, name)
					}
					return true
				})
				if len(host) == 0 || marks {
					continue
				}
				if _, ok := hostReaders[key]; ok {
					used[key] = true
					continue
				}
				t.Errorf("%s reads %s without calling java.ProcessDefault: mark it, or list it in hostReaders with why", key, strings.Join(host, ", "))
			}
		}
	}
	for k := range hostReaders {
		if !used[k] {
			t.Errorf("hostReaders lists %s, which reads nothing of its host: remove it", k)
		}
	}
}
