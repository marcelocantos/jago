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
	"sort"
	"strings"
	"testing"
)

// Round 3, maps 112: a ClassCastException named a runtime struct by its Go
// type (*java.unmodifiableEntry) where the JVM names the JDK class. A value
// with no Class_ method is named from its Go type (classOfGoType), so every
// struct a Java program can hold as an object must have Class_. The test
// finds, by type-checking this package, every named struct type whose
// method set has a method of a Java object (ToString, HashCode, Equals, the
// collection, iterator, entry and stream methods) and requires Class_.
func TestRuntimeObjectsHaveJavaClasses(t *testing.T) {
	fset := token.NewFileSet()
	pkgs, err := parser.ParseDir(fset, ".", func(fi os.FileInfo) bool { return !strings.HasSuffix(fi.Name(), "_test.go") }, 0)
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, p := range pkgs {
		for _, f := range p.Files {
			files = append(files, f)
		}
	}
	conf := types.Config{Importer: importer.ForCompiler(fset, "source", nil), Error: func(error) {}}
	pkg, _ := conf.Check("java", fset, files, nil)
	if pkg == nil {
		t.Fatal("type check failed")
	}
	javaish := []string{"ToString", "HashCode", "Equals", "HasNext", "GetKey", "Size", "Iterator", "Get", "Apply", "Run", "Compare"}
	var missing []string
	for _, name := range pkg.Scope().Names() {
		tn, ok := pkg.Scope().Lookup(name).(*types.TypeName)
		if !ok || tn.IsAlias() {
			continue
		}
		named, ok := tn.Type().(*types.Named)
		if !ok || named.TypeParams().Len() > 0 {
			continue
		}
		if _, ok := named.Underlying().(*types.Struct); !ok {
			continue
		}
		ms := types.NewMethodSet(types.NewPointer(named))
		has := func(m string) bool { return ms.Lookup(pkg, m) != nil }
		if has("Class_") || name == "ClassInit" { // ClassInit is a class's initialisation state, not a Java object
			continue
		}
		for _, m := range javaish {
			if has(m) {
				missing = append(missing, name+" (has "+m+")")
				break
			}
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Errorf("%d runtime structs a program can hold as objects have no Class_, so their class name would be the Go type's:\n%s", len(missing), strings.Join(missing, "\n"))
	}
}
