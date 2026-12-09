// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package model

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/marcelocantos/jago/internal/appjar"
	"github.com/marcelocantos/jago/internal/frontend"
)

// build exports testdata/ctors and builds the model over javac's own
// class output.
func build(t *testing.T) (*Model, []*frontend.Unit) {
	t.Helper()
	tmp := t.TempDir()
	if _, err := frontend.Export(&frontend.Args{SourceRoots: []string{"testdata/ctors"}, OutDir: filepath.Join(tmp, "trees"), WorkDir: tmp}); err != nil {
		t.Fatal(err)
	}
	units, err := frontend.Load(filepath.Join(tmp, "trees"))
	if err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(filepath.Join(tmp, "classes"), nil)
	if err != nil {
		t.Fatal(err)
	}
	return Build(app, units), units
}

// calls lists what the method's source wrote: its tree and the
// initialisers javac folds into it.
func calls(m *Method) string {
	var out []string
	for _, init := range m.Inits {
		for _, c := range SourceCalls(init) {
			out = append(out, c.Owner+"."+c.Name)
		}
	}
	if m.Tree != nil {
		for _, c := range SourceCalls(m.Tree) {
			out = append(out, c.Owner+"."+c.Name)
		}
	}
	return strings.Join(out, " ")
}

// Found by the T5 review (docs/reviews/T5-review.md): a constructor
// tree was attached to every compiled constructor it could be a suffix
// of.
func TestEachConstructorGetsItsOwnTree(t *testing.T) {
	m, _ := build(t)
	if n := m.Errors(); n != 0 {
		t.Fatalf("diagnostics: %v", m.Diagnostics)
	}
	want := map[string]map[string]string{
		"demo/Shapes$Colour": {
			"(Ljava/lang/String;II)V":                  "java/lang/String.valueOf",
			"(Ljava/lang/String;ILjava/lang/String;)V": "java/lang/String.trim",
		},
		"demo/Shapes$Inner": {
			"(Ldemo/Shapes;I)V":                   "java/lang/Math.abs",
			"(Ldemo/Shapes;JLjava/lang/String;)V": "java/lang/String.length",
		},
	}
	for class, ctors := range want {
		seen := map[*frontend.Node]bool{}
		for _, meth := range m.Classes[class].Methods {
			if meth.Decl.Name != "<init>" {
				continue
			}
			call, ok := ctors[meth.Decl.Descriptor]
			if !ok {
				t.Errorf("%s: unexpected constructor %s", class, meth.Decl.Descriptor)
				continue
			}
			if meth.Tree == nil {
				t.Errorf("%s%s: no tree", class, meth.Decl.Descriptor)
				continue
			}
			if seen[meth.Tree] {
				t.Errorf("%s: one tree attached to two constructors", class)
			}
			seen[meth.Tree] = true
			if got := calls(meth); !strings.Contains(got, call) {
				t.Errorf("%s%s: calls %q, want it to contain %s", class, meth.Decl.Descriptor, got, call)
			}
		}
	}
}

// Field initialisers and static blocks are part of what a constructor
// and the static initialiser call.
func TestInitialisersBelongToTheirMethods(t *testing.T) {
	m, _ := build(t)
	for _, meth := range m.Classes["demo/Shapes"].Methods {
		got := calls(meth)
		switch meth.Decl.Name + meth.Decl.Descriptor {
		case "<init>(I)V":
			if !strings.Contains(got, "java/lang/Integer.parseInt") {
				t.Errorf("Shapes(int) calls %q: the field initialiser's call is missing", got)
			}
		case "<init>()V":
			if strings.Contains(got, "parseInt") {
				t.Errorf("Shapes() delegates to this(...): initialisers do not run in it, calls %q", got)
			}
		case "<clinit>()V":
			if !strings.Contains(got, "java/util/List.of") || !strings.Contains(got, "java/lang/Math.max") {
				t.Errorf("<clinit> calls %q: a static field initialiser's or static block's call is missing", got)
			}
		}
	}
}

// Found by round 2 of the T5 review: the constructors of a local class
// that captures variables each get their own tree.
func TestLocalClassConstructors(t *testing.T) {
	m, _ := build(t)
	c := m.Classes["demo/Shapes$1Local"]
	if c == nil {
		t.Fatal("local class not in the model")
	}
	seen := map[*frontend.Node]bool{}
	n := 0
	for _, meth := range c.Methods {
		if meth.Decl.Name != "<init>" {
			continue
		}
		n++
		if meth.Tree == nil || seen[meth.Tree] {
			t.Errorf("Local%s: no tree of its own", meth.Decl.Descriptor)
		}
		seen[meth.Tree] = true
		want := "<init>"
		if strings.Contains(meth.Decl.Descriptor, "ILjava/lang/String;Ljava/lang/String;") {
			want = "java/lang/String.concat"
		}
		if got := calls(meth); !strings.Contains(got, want) {
			t.Errorf("Local%s calls %q, want %s", meth.Decl.Descriptor, got, want)
		}
	}
	if n != 2 {
		t.Errorf("%d constructors, want 2", n)
	}
}

// An array constructor reference compiles to an allocation, not a call.
func TestCrossCheckAcceptsArrayConstructorReference(t *testing.T) {
	m, _ := build(t)
	if _, missing := m.CrossCheck(); len(missing) != 0 {
		t.Errorf("source calls not in bytecode: %v", missing)
	}
}

func TestRecordMembers(t *testing.T) {
	m, _ := build(t)
	for _, meth := range m.Classes["demo/Shapes$Pair"].Methods {
		switch meth.Decl.Name {
		case "sum":
			if meth.Tree == nil {
				t.Error("Pair.sum is written in the source and has no tree")
			}
		case "a", "b", "equals", "hashCode", "toString":
			if !meth.Implicit {
				t.Errorf("Pair.%s is implicit", meth.Decl.Name)
			}
		}
	}
}

// A captured wildcard is written as its bound and the node says so.
func TestCapturedTypesAreFlagged(t *testing.T) {
	_, units := build(t)
	flagged := 0
	for _, u := range units {
		u.Tree.Walk(func(n *frontend.Node) bool {
			if n.Captured {
				flagged++
				if !strings.Contains(n.Type, "java/lang/Number") {
					t.Errorf("captured type at line %d written as %s", n.Line, n.Type)
				}
			}
			return true
		})
	}
	if flagged == 0 {
		t.Error("xs.get(0) on List<? extends Number> has a captured type and no node is flagged")
	}
}

// A source class with no class file, and a class file with no source,
// are both errors, never silently dropped.
func TestMismatchesAreErrors(t *testing.T) {
	tmp := t.TempDir()
	if _, err := frontend.Export(&frontend.Args{SourceRoots: []string{"testdata/ctors"}, OutDir: filepath.Join(tmp, "trees"), WorkDir: tmp}); err != nil {
		t.Fatal(err)
	}
	units, _ := frontend.Load(filepath.Join(tmp, "trees"))
	classes := filepath.Join(tmp, "classes")
	if err := os.Remove(filepath.Join(classes, "demo", "Shapes$Pair.class")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(classes, "demo", "Trash.class"), []byte("not a class"), 0o644); err != nil {
		t.Fatal(err)
	}
	app, err := appjar.Load(classes, nil)
	if err != nil {
		t.Fatal(err)
	}
	m := Build(app, units)
	var msgs []string
	for _, d := range m.Diagnostics {
		if d.Severity == "error" {
			msgs = append(msgs, d.Class+" "+d.Message)
		}
	}
	all := strings.Join(msgs, "\n")
	for _, want := range []string{"demo/Shapes$Pair source class has no class file", "class file could not be read"} {
		if !strings.Contains(all, want) {
			t.Errorf("no error containing %q in:\n%s", want, all)
		}
	}
}
