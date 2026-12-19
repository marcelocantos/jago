// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package child

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestCmdHidesExecCmd is the compile-time half of the launch ban: another
// package cannot name the embedded exec.Cmd and call Start on it.
func TestCmdHidesExecCmd(t *testing.T) {
	typ := reflect.TypeOf(Cmd{})
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		if f.PkgPath == "" && f.Type == reflect.TypeOf(&execCmd{}) {
			t.Fatalf("field %s exports *exec.Cmd", f.Name)
		}
	}
	if _, ok := typ.FieldByName("Cmd"); ok {
		t.Fatal("Cmd has an exported field named Cmd")
	}
}

func TestLaunchBanFixtures(t *testing.T) {
	root := filepath.Join("testdata", "launchban")
	bad, err := launchFindings(filepath.Join(root, "bad"))
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(root, "bad"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		hit := false
		for _, f := range bad {
			if strings.Contains(f, e.Name()) {
				hit = true
				break
			}
		}
		if !hit {
			t.Errorf("fixture %s was not reported\n%s", e.Name(), strings.Join(bad, "\n"))
		}
	}
	ok, err := launchFindings(filepath.Join(root, "ok"))
	if err != nil {
		t.Fatal(err)
	}
	if len(ok) > 0 {
		t.Errorf("negative fixtures:\n%s", strings.Join(ok, "\n"))
	}
}

func TestOnlyChildStartsProcesses(t *testing.T) {
	found, err := launchFindings(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if len(found) > 0 {
		t.Errorf("start processes with internal/child (child.Test in a test, child.CommandContext elsewhere), so none can outlive its test:\n%s", strings.Join(found, "\n"))
	}
}

func launchFindings(root string) ([]string, error) {
	var found []string
	fset := token.NewFileSet()
	imp := &stdlibImporter{base: importer.Default(), cache: map[string]*types.Package{}}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(root, path)
		if skipLaunchDir(rel, d.Name()) {
			return filepath.SkipDir
		}
		got, err := dirFindings(fset, imp, path, rel)
		if err != nil {
			return err
		}
		found = append(found, got...)
		return nil
	})
	return found, err
}

// skipLaunchDir matches what go test ./... does not build, plus this
// package, which is the one allowed to start a process.
func skipLaunchDir(rel, base string) bool {
	if rel == "." {
		return false
	}
	if strings.HasPrefix(base, ".") || base == "testdata" || base == "vendor" {
		return true
	}
	return rel == "docs" || rel == "bin" || rel == filepath.Join("internal", "child")
}

func dirFindings(fset *token.FileSet, imp types.Importer, dir, rel string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var goFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") {
			goFiles = append(goFiles, e.Name())
		}
	}
	if len(goFiles) == 0 {
		return nil, nil
	}
	pkg, err := build.ImportDir(dir, 0)
	matched := map[string]bool{}
	var groups [][]string
	if err == nil {
		if files := append(append([]string{}, pkg.GoFiles...), pkg.TestGoFiles...); len(files) > 0 {
			groups = append(groups, files)
			for _, n := range files {
				matched[n] = true
			}
		}
		if len(pkg.XTestGoFiles) > 0 {
			groups = append(groups, pkg.XTestGoFiles)
			for _, n := range pkg.XTestGoFiles {
				matched[n] = true
			}
		}
	}
	for _, n := range goFiles {
		if !matched[n] {
			groups = append(groups, []string{n})
		}
	}
	var found []string
	for _, group := range groups {
		got, err := groupFindings(fset, imp, dir, rel, group)
		if err != nil {
			return nil, err
		}
		found = append(found, got...)
	}
	return found, nil
}

func groupFindings(fset *token.FileSet, imp types.Importer, dir, rel string, names []string) ([]string, error) {
	files := make([]*ast.File, 0, len(names))
	for _, n := range names {
		f, err := parser.ParseFile(fset, filepath.Join(dir, n), nil, 0)
		if err != nil {
			return nil, err
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		return nil, nil
	}
	info := &types.Info{
		Uses:  map[*ast.Ident]types.Object{},
		Types: map[ast.Expr]types.TypeAndValue{},
	}
	conf := types.Config{Importer: imp, DisableUnusedImportCheck: true, Error: func(error) {}}
	_, _ = conf.Check(rel, fset, files, info)
	var found []string
	report := func(n ast.Node, what string) {
		pos := fset.Position(n.Pos())
		name := pos.Filename
		if rel != "" && rel != "." {
			name = filepath.Join(rel, filepath.Base(pos.Filename))
		} else {
			name = filepath.Base(pos.Filename)
		}
		found = append(found, fmt.Sprintf("%s:%d: %s", name, pos.Line, what))
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if bannedCall(info, n) {
					report(n, describeCall(info, n))
				}
			case *ast.CompositeLit:
				if isExecCmdExpr(info, n.Type) {
					report(n, "exec.Cmd{}")
				}
			case *ast.ValueSpec:
				if isExecCmdExpr(info, n.Type) {
					report(n, "var exec.Cmd")
				}
			}
			return true
		})
	}
	return found, nil
}

func bannedCall(info *types.Info, call *ast.CallExpr) bool {
	if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "new" && len(call.Args) == 1 && isExecCmdExpr(info, call.Args[0]) {
		return true
	}
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return bannedObject(info.Uses[fun])
	case *ast.SelectorExpr:
		return bannedObject(info.Uses[fun.Sel])
	default:
		return false
	}
}

func describeCall(info *types.Info, call *ast.CallExpr) string {
	if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "new" {
		return "new(exec.Cmd)"
	}
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		if obj := info.Uses[fun]; obj != nil && obj.Pkg() != nil {
			return obj.Pkg().Path() + "." + obj.Name()
		}
		return fun.Name
	case *ast.SelectorExpr:
		if obj := info.Uses[fun.Sel]; obj != nil && obj.Pkg() != nil {
			return obj.Pkg().Path() + "." + obj.Name()
		}
		return fun.Sel.Name
	default:
		return "call"
	}
}

func bannedObject(obj types.Object) bool {
	if obj == nil || obj.Pkg() == nil {
		return false
	}
	switch obj.Pkg().Path() {
	case "os/exec":
		switch obj.Name() {
		case "Command", "CommandContext":
			return true
		case "Start", "Run", "Output", "CombinedOutput":
			sig, ok := obj.Type().(*types.Signature)
			return ok && sig.Recv() != nil && isExecCmdType(sig.Recv().Type())
		default:
			return false
		}
	case "os":
		return obj.Name() == "StartProcess"
	case "syscall":
		switch obj.Name() {
		case "Exec", "ForkExec", "StartProcess":
			return true
		default:
			return false
		}
	default:
		return false
	}
}

func isExecCmdExpr(info *types.Info, e ast.Expr) bool {
	if e == nil {
		return false
	}
	tv, ok := info.Types[e]
	return ok && isExecCmdType(tv.Type)
}

func isExecCmdType(t types.Type) bool {
	for t != nil {
		switch u := t.(type) {
		case *types.Pointer:
			t = u.Elem()
		case *types.Slice:
			t = u.Elem()
		case *types.Array:
			t = u.Elem()
		case *types.Named:
			obj := u.Obj()
			return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == "os/exec" && obj.Name() == "Cmd"
		default:
			return false
		}
	}
	return false
}

// stdlibImporter loads the standard library from export data and turns
// every other import into an empty package, so a file can be typechecked
// without building the rest of the module. os/exec, os and syscall still
// resolve to the real objects.
type stdlibImporter struct {
	base  types.Importer
	cache map[string]*types.Package
}

func (s *stdlibImporter) Import(path string) (*types.Package, error) {
	if p, ok := s.cache[path]; ok {
		return p, nil
	}
	if strings.Contains(path, ".") {
		p := types.NewPackage(path, path[strings.LastIndex(path, "/")+1:])
		p.MarkComplete()
		s.cache[path] = p
		return p, nil
	}
	p, err := s.base.Import(path)
	if err != nil {
		// A package this file cannot load is not os/exec. An empty
		// package keeps the rest of the file typechecked.
		p = types.NewPackage(path, path)
		p.MarkComplete()
	}
	s.cache[path] = p
	return p, nil
}
