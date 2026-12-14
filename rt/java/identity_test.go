// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package java

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"runtime"
	"sort"
	"strings"
	"testing"
)

func TestCoveragePreservesClosureIdentity(t *testing.T) {
	const ref = "java/util/function/IntSupplier.getAsInt()I"
	capture := func(n int32) func() int32 { return func() int32 { return n } }
	a, b := capture(2), capture(3)
	x, y, z := CoverFunc(ref, a), CoverFunc(ref, a), CoverFunc(ref, b)
	if !Same(x, y) || Same(x, z) || IdentityHashCode(x) != IdentityHashCode(y) || x() != 2 || z() != 3 {
		t.Fatal("instrumentation changed closure identity or behaviour")
	}
}

// TestNoInterfaceComparisons fails on Go's == or != between two values
// of empty interface type, and on a map or switch keyed by one, in the
// runtime's own source (D87). A Java array is a slice and a lambda a
// func: Go panics comparing two of either ("comparing uncomparable
// type"), and compares funcs by nothing it can see. Reference equality
// is Same; a comparison the code knows to be safe says so with a
// comment "same:ok" on its line.
func TestNoInterfaceComparisons(t *testing.T) {
	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	src := map[string][]string{}
	for _, e := range entries {
		n := e.Name()
		if !strings.HasSuffix(n, ".go") || strings.HasSuffix(n, "_test.go") {
			continue
		}
		data, err := os.ReadFile(n)
		if err != nil {
			t.Fatal(err)
		}
		f, err := parser.ParseFile(fset, n, data, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
		src[n] = strings.Split(string(data), "\n")
	}
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil)}
	pkg, err := conf.Check("java", fset, files, info)
	if err != nil {
		t.Fatal(err)
	}
	empty := func(e ast.Expr) bool {
		tv, ok := info.Types[e]
		if !ok || tv.IsNil() {
			return false
		}
		it, ok := tv.Type.Underlying().(*types.Interface)
		return ok && it.NumMethods() == 0
	}
	var bad []string
	report := func(pos token.Pos, what string) {
		p := fset.Position(pos)
		if line := src[p.Filename][p.Line-1]; strings.Contains(line, "same:ok") {
			return
		}
		bad = append(bad, p.String()+": "+what)
	}
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BinaryExpr:
				if (x.Op == token.EQL || x.Op == token.NEQ) && empty(x.X) && empty(x.Y) {
					report(x.OpPos, "== on two interface values: use Same")
				}
			case *ast.MapType:
				if tv, ok := info.Types[x.Key]; ok {
					if it, ok := tv.Type.Underlying().(*types.Interface); ok && it.NumMethods() == 0 {
						report(x.Pos(), "a map keyed by an interface value")
					}
				}
			case *ast.SwitchStmt:
				if x.Tag != nil && empty(x.Tag) {
					for _, c := range x.Body.List {
						for _, e := range c.(*ast.CaseClause).List {
							if tv := info.Types[e]; tv.Value == nil && !tv.IsNil() {
								report(e.Pos(), "a switch case comparing interface values")
							}
						}
					}
				}
			}
			return true
		})
	}
	// A Java object must have an address of its own: a struct Go gives
	// no size can share one with another zero-sized allocation, so ==
	// and identityHashCode would join two distinct objects.
	sizes := types.SizesFor("gc", runtime.GOARCH)
	scope := pkg.Scope()
	for _, name := range scope.Names() {
		tn, ok := scope.Lookup(name).(*types.TypeName)
		if !ok {
			continue
		}
		if nt, ok := tn.Type().(*types.Named); ok && nt.TypeParams().Len() > 0 {
			continue
		}
		st, ok := tn.Type().Underlying().(*types.Struct)
		if !ok || sizes.Sizeof(st) != 0 {
			continue
		}
		for _, recv := range []types.Type{tn.Type(), types.NewPointer(tn.Type())} {
			if obj, _, _ := types.LookupFieldOrMethod(recv, true, pkg, "Class_"); obj != nil {
				p := fset.Position(tn.Pos())
				if !strings.Contains(src[p.Filename][p.Line-1], "same:ok") {
					bad = append(bad, p.String()+": "+name+" is a zero-sized Java object")
				}
				break
			}
		}
	}
	sort.Strings(bad)
	for _, b := range bad {
		t.Error(b)
	}
}
